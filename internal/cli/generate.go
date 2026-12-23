package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/deploygen"
	"schema-first-demo/internal/ir"
	"schema-first-demo/internal/tmplpack"

	"go.yaml.in/yaml/v3"
)

func Generate(projectDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	if cfg.Template == "go-review" {
		if err := runCmd(absDir, buildToolEnv(), "buf", "generate"); err != nil {
			return err
		}
		return runCmd(absDir, buildToolEnv(), "go", "run", "./cmd/xstate")
	}
	if cfg.isReviewWorker() {
		return runCmd(absDir, buildToolEnv(), "npm", "run", "generate")
	}
	if err := SyncPlatformProtos(absDir, cfg); err != nil {
		return err
	}

	sfExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve sf executable path: %w", err)
	}
	sfExeSlash := filepath.ToSlash(sfExe)
	env := buildToolEnv()
	sfTmp := filepath.Join(absDir, ".sf")
	if err := os.MkdirAll(sfTmp, 0o755); err != nil {
		return err
	}

	nodes, err := discover(absDir, cfg)
	if err != nil {
		return err
	}
	plan, err := planBusiness(absDir, cfg, nodes)
	if err != nil {
		return err
	}
	// [1/7] buf generate using single-binary multicall `sf _plugin go|ts|docs`
	fmt.Printf("\n[%s] [1/7] buf generate (multicall sf _plugin)...\n", cfg.Name)
	var bufGen strings.Builder
	fmt.Fprintf(&bufGen, `version: v2
clean: false
managed:
  enabled: true
  override:
    - file_option: go_package_prefix
      value: %s/%s
    - file_option: go_package_prefix
      path: proto/%s
      value: %s/backend
  disable:
    - file_option: go_package
      module: buf.build/bufbuild/protovalidate
    - file_option: go_package
      module: buf.build/googleapis/googleapis
plugins:
`, cfg.GoModule, filepath.ToSlash(cfg.Targets.Go.ProtoOut), privateRoot, cfg.GoModule)
	managed := bufGen.String()
	fmt.Fprintf(&bufGen, `  - local: protoc-gen-go
    out: %s
    opt: paths=source_relative
  - local: protoc-gen-go-http
    out: %s
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: %s
    opt: [paths=source_relative, require_unimplemented_servers=false]
  - local: protoc-gen-connect-openapi
    out: %s
    strategy: all
    opt:
      - format=yaml
      - allow-get
      - path=openapi.yaml
  - local: [%q, "_plugin", "go"]
    out: %s
    strategy: all
    opt: paths=source_relative
`,
		filepath.ToSlash(filepath.Join(absDir, cfg.Targets.Go.ProtoOut)),
		filepath.ToSlash(filepath.Join(absDir, cfg.Targets.Go.ProtoOut)),
		filepath.ToSlash(filepath.Join(absDir, cfg.Targets.Go.ProtoOut)),
		filepath.ToSlash(filepath.Join(absDir, cfg.Targets.Portal.OpenAPIOut)),
		sfExeSlash, filepath.ToSlash(filepath.Join(absDir, cfg.Targets.Go.SFOut)),
	)

	if cfg.TSEnabled() {
		esPlugin, err := findInAncestorNodeModules(absDir, filepath.Join("@bufbuild", "protoc-gen-es", "bin", "protoc-gen-es"))
		if err != nil {
			return err
		}
		cqPlugin, err := findInAncestorNodeModules(absDir, filepath.Join("@connectrpc", "protoc-gen-connect-query", "bin", "protoc-gen-connect-query"))
		if err != nil {
			return err
		}
		fmt.Fprintf(&bufGen, `  - local: ["node", %q]
    out: %s
    include_imports: true
    opt:
      - target=ts
      - import_extension=none
    strategy: all
  - local: ["node", %q]
    out: %s
    opt:
      - target=ts
      - import_extension=none
    strategy: all
  - local: [%q, "_plugin", "ts"]
    out: %s
    strategy: all
`,
			filepath.ToSlash(esPlugin), filepath.ToSlash(filepath.Join(absDir, cfg.Targets.TS.ProtoOut)),
			filepath.ToSlash(cqPlugin), filepath.ToSlash(filepath.Join(absDir, cfg.Targets.TS.ProtoOut)),
			sfExeSlash, filepath.ToSlash(filepath.Join(absDir, cfg.Targets.TS.SFOut)),
		)
	}

	bufGenPath := filepath.Join(sfTmp, "buf.gen.yaml")
	if err := os.WriteFile(bufGenPath, []byte(bufGen.String()), 0o644); err != nil {
		return err
	}
	// Filter at Buf's input boundary, before *any* public transport or SDK plugin.
	dir := filepath.Join(absDir, cfg.Schema.BufDir)
	args := []string{"generate", "--template", bufGenPath}
	privateDir := "proto/" + privateRoot
	if dirExists(filepath.Join(dir, privateDir)) {
		image, err := publicImage(sfTmp, nodes)
		if err != nil {
			return err
		}
		args = append(args, image)
		// The backend/internal subtree is also a compiler-enforced Go boundary.
		stage, err := os.MkdirTemp(sfTmp, "private-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		private := managed + fmt.Sprintf(`  - local: protoc-gen-go
    out: %q
    opt: paths=source_relative
`, filepath.ToSlash(stage))
		if err := runCmd(dir, env, "buf", "generate", "--template", private, "--path", privateDir); err != nil {
			return err
		}
		if err := filepath.WalkDir(stage, func(file string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(stage, file)
			if err != nil {
				return err
			}
			body, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			return plan.add(filepath.Join(absDir, "backend", rel), body, true)
		}); err != nil {
			return err
		}
	}
	if err := runCmd(dir, env, "buf", args...); err != nil {
		return err
	}
	docs := managed + fmt.Sprintf("  - local: [%q, \"_plugin\", \"docs\"]\n    out: %q\n    strategy: all\n", sfExeSlash, filepath.ToSlash(filepath.Join(absDir, "gen")))
	if err := runCmd(dir, env, "buf", "generate", "--template", docs); err != nil {
		return err
	}
	if err := plan.apply(); err != nil {
		return err
	}

	// [2/7] Atlas migrations
	fmt.Printf("\n[%s] [2/7] Atlas migrate diff & hash...\n", cfg.Name)
	dbDir := filepath.Join(absDir, cfg.Schema.DBDir)
	_ = os.MkdirAll(filepath.Join(dbDir, "migrations"), 0o755)
	if atlasBin := findAtlasBin(); atlasBin != "" && cfg.DB == "sqlite" {
		if err := runCmd(dbDir, env, atlasBin, "migrate", "diff", "--env", "local", "sync_schema"); err != nil {
			fmt.Printf("  (atlas diff note: %v)\n", err)
		}
		_ = runCmd(dbDir, env, atlasBin, "migrate", "hash", "--env", "local")
	}

	// [3/7] sqlc generate
	fmt.Printf("\n[%s] [3/7] sqlc generate...\n", cfg.Name)
	if err := runCmd(dbDir, env, "sqlc", "generate"); err != nil {
		return err
	}

	// [4/7] goverter mappers
	fmt.Printf("\n[%s] [4/7] goverter mappers...\n", cfg.Name)
	if fileExists(filepath.Join(absDir, "go.mod")) {
		if err := runCmd(absDir, env, "go", "mod", "tidy"); err != nil {
			return err
		}
	}
	mapperDir := filepath.Join(absDir, cfg.Targets.Go.MapperDir)
	if info, err := os.Stat(mapperDir); err == nil && info.IsDir() {
		if err := runCmd(absDir, env, "goverter", "gen", "./"+filepath.ToSlash(cfg.Targets.Go.MapperDir)+"/..."); err != nil {
			return err
		}
	}

	// [5/8] dbsnapshot + tbls doc (SQLite)
	var dbSnap *dbsnapshot.Schema
	if cfg.DB == "sqlite" {
		fmt.Printf("\n[%s] [5/8] dbsnapshot + tbls doc...\n", cfg.Name)
		sc, err := dbsnapshot.IntrospectSQLFile(cfg.Name, filepath.Join(absDir, cfg.Schema.DBFile))
		if err != nil {
			return err
		}
		dbSnap = sc
		snapJSON := filepath.Join(sfTmp, "tbls-schema.json")
		if err := sc.WriteTBLSJSON(snapJSON); err != nil {
			return err
		}
		fmt.Printf("  introspected %d tables, %d relations\n", len(sc.Tables), len(sc.Relations))
		tblsOut := filepath.Join(absDir, "gen", "docs", "db")
		_ = os.RemoveAll(tblsOut)
		_ = os.MkdirAll(tblsOut, 0o755)
		tblsCfgPath := filepath.Join(sfTmp, "tbls.yml")
		if err := os.WriteFile(tblsCfgPath, []byte(buildTBLSConfig(cfg, absDir, snapJSON, tblsOut)), 0o644); err != nil {
			return err
		}
		if err := runCmd(absDir, env, "tbls", "doc", "--config", tblsCfgPath, "--force"); err != nil {
			return err
		}
	}

	// [6/8] Schema IR, Docker/Compose/K8s deploy artifacts & custom generators
	fmt.Printf("\n[%s] [6/8] Schema IR, deploy artifacts & custom generators...\n", cfg.Name)
	schemaIR, err := buildSchemaIR(absDir, cfg, dbSnap)
	if err != nil {
		return err
	}
	if cfg.DeployEnabled() {
		overrideDir := filepath.Join(absDir, filepath.FromSlash(cfg.Templates.OverrideDir))
		if err := deploygen.Generate(absDir, schemaIR, overrideDir); err != nil {
			return err
		}
	}
	irFilePath := filepath.Join(absDir, "gen", "ir", "schema-ir.json")
	for _, g := range cfg.Generators {
		label := g.Name
		if label == "" {
			label = g.TemplateDir
		}
		if g.TemplateDir != "" {
			srcDir := filepath.Join(absDir, filepath.FromSlash(g.TemplateDir))
			outDir := filepath.Join(absDir, filepath.FromSlash(g.Out))
			fmt.Printf("  running custom template generator %q (%s -> %s)\n", label, g.TemplateDir, g.Out)
			if err := tmplpack.RenderTree(os.DirFS(srcDir), ".", outDir, schemaIR, [2]string{}, true); err != nil {
				return fmt.Errorf("custom generator %q: %w", label, err)
			}
		}
		if len(g.Command) > 0 {
			fmt.Printf("  running custom command generator %q\n", label)
			genEnv := append(append([]string(nil), env...),
				"SF_IR_FILE="+irFilePath,
				"SF_PROJECT_DIR="+absDir,
			)
			if err := runCmd(absDir, genEnv, g.Command[0], g.Command[1:]...); err != nil {
				return fmt.Errorf("custom generator %q: %w", label, err)
			}
		}
	}

	// [7/8] LikeC4 build & [8/8] Astro Starlight sync (when portal enabled)
	if cfg.PortalEnabled() {
		fmt.Printf("\n[%s] [7/8] LikeC4 interactive architecture build...\n", cfg.Name)
		archStage := filepath.Join(sfTmp, "likec4-src")
		_ = os.RemoveAll(archStage)
		_ = os.MkdirAll(archStage, 0o755)
		if err := copyGlob(filepath.Join(absDir, cfg.Schema.ArchDir), "*.c4", archStage); err != nil {
			return err
		}
		if genC4 := filepath.Join(absDir, "gen", "arch", "generated.c4"); fileExists(genC4) {
			if err := copyFile(genC4, filepath.Join(archStage, "generated.c4")); err != nil {
				return err
			}
		}
		likec4Out := filepath.Join(absDir, cfg.Targets.Portal.LikeC4Out)
		_ = os.MkdirAll(likec4Out, 0o755)
		likec4Bin, err := findLikeC4(absDir)
		if err != nil {
			return err
		}
		if err := runCmd(filepath.Dir(filepath.Dir(filepath.Dir(likec4Bin))), env, likec4Bin, "build", archStage, "-o", likec4Out, "--base", "/likec4/", "--use-hash-history"); err != nil {
			return err
		}

		fmt.Printf("\n[%s] [8/8] Syncing generated docs into Astro Starlight...\n", cfg.Name)
		if err := syncStarlightDocs(absDir, cfg); err != nil {
			return err
		}
	}

	fmt.Printf("\n[%s] All schema-first artifacts generated successfully!\n", cfg.Name)
	return nil
}

func findLikeC4(projectDir string) (string, error) {
	for _, rel := range []string{filepath.Join(".bin", "likec4.CMD"), filepath.Join(".bin", "likec4")} {
		if p, err := findInAncestorNodeModules(projectDir, rel); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("likec4 binary not found above %s (run pnpm install)", projectDir)
}

func buildTBLSConfig(cfg *ProjectConfig, absDir, snapJSON, tblsOut string) string {
	header := fmt.Sprintf(`name: %s
desc: Auto-generated database dictionary and ER diagram from %s
dsn: json://%s
docPath: %s
format:
  adjust: true
  sort: true
er:
  format: mermaid
  comment: true
`, cfg.Name, filepath.ToSlash(cfg.Schema.DBFile), filepath.ToSlash(snapJSON), filepath.ToSlash(tblsOut))
	if raw, err := os.ReadFile(filepath.Join(absDir, cfg.Schema.DBDir, ".tbls.yml")); err == nil {
		if idx := strings.Index(string(raw), "comments:"); idx >= 0 {
			header += string(raw)[idx:]
		}
	}
	return header
}

func syncStarlightDocs(absDir string, cfg *ProjectConfig) error {
	pubDir := filepath.Join(absDir, cfg.Targets.Portal.PublicDir)
	genDocsDir := filepath.Join(absDir, cfg.Targets.Portal.DocsDir)
	_ = os.MkdirAll(pubDir, 0o755)
	_ = os.RemoveAll(genDocsDir)
	_ = os.MkdirAll(genDocsDir, 0o755)

	if openAPI := filepath.Join(absDir, cfg.Targets.Portal.OpenAPIOut, "openapi.yaml"); fileExists(openAPI) {
		if err := copyAndEnrichOpenAPI(openAPI, filepath.Join(pubDir, "openapi.yaml"), cfg); err != nil {
			return err
		}
	}
	for _, sub := range []string{"services", "specs", "deploy"} {
		if src := filepath.Join(absDir, "gen", "docs", sub); dirExists(src) {
			if err := copyDir(src, filepath.Join(genDocsDir, sub)); err != nil {
				return err
			}
		}
	}
	if dbSrc := filepath.Join(absDir, "gen", "docs", "db"); dirExists(dbSrc) {
		dbDest := filepath.Join(genDocsDir, "db")
		_ = os.MkdirAll(dbDest, 0o755)
		mdLinkRe := regexp.MustCompile(`\]\(([^)#]+)\.md\)`)
		entries, _ := os.ReadDir(dbSrc)
		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dbSrc, e.Name()))
			if err != nil {
				return err
			}
			base := strings.TrimSuffix(e.Name(), ".md")
			title, outName := "Table: "+base, e.Name()
			if base == "README" {
				title, outName = "Database Overview & ERD", "index.md"
			}
			body := mdLinkRe.ReplaceAllString(string(raw), "](/generated/db/$1/)")
			body = strings.ReplaceAll(body, "/generated/db/README/", "/generated/db/")
			fm := fmt.Sprintf("---\ntitle: %q\ndescription: \"Auto-generated by tbls from schema/db/schema.sql\"\n---\n\n", title)
			if err := os.WriteFile(filepath.Join(dbDest, outName), []byte(fm+body), 0o644); err != nil {
				return err
			}
		}
	}
	if aiSrc := filepath.Join(absDir, "gen", "ai-context"); dirExists(aiSrc) {
		aiDest := filepath.Join(genDocsDir, "ai-context")
		_ = os.MkdirAll(aiDest, 0o755)
		entries, _ := os.ReadDir(aiSrc)
		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(aiSrc, e.Name()))
			if err != nil {
				return err
			}
			base := strings.TrimSuffix(e.Name(), ".md")
			title, outName := "AI Spec: "+base, e.Name()
			if base == "INDEX" {
				title, outName = "AI Context Pack Index", "index.md"
			}
			fm := fmt.Sprintf("---\ntitle: %q\ndescription: \"Generated concise context for Vibe Coding\"\n---\n\n", title)
			if err := os.WriteFile(filepath.Join(aiDest, outName), []byte(fm+string(raw)), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func buildSchemaIR(absDir string, cfg *ProjectConfig, dbSnap *dbsnapshot.Schema) (*ir.SchemaIR, error) {
	var protoIR ir.ProtoIR
	protoIRPath := filepath.Join(absDir, "gen", "ir", "proto-ir.json")
	if raw, err := os.ReadFile(protoIRPath); err == nil {
		if err := json.Unmarshal(raw, &protoIR); err != nil {
			return nil, fmt.Errorf("parse %s: %w", protoIRPath, err)
		}
	}
	schemaIR := &ir.SchemaIR{
		Project: ir.ProjectIR{
			Name:     cfg.Name,
			GoModule: cfg.GoModule,
			DB:       cfg.DB,
			Template: cfg.Template,
		},
		Deploy: ir.DeployIR{
			Enabled:     cfg.DeployEnabled(),
			OutDir:      cfg.Deploy.OutDir,
			Registry:    cfg.Deploy.Registry,
			Namespace:   cfg.Deploy.Namespace,
			BackendPort: cfg.Deploy.BackendPort,
			WebPort:     cfg.Deploy.WebPort,
			DocsPort:    cfg.Deploy.DocsPort,
			Replicas:    cfg.Deploy.Replicas,
			ImageTag:    "latest",
			Host:        cfg.Deploy.Host,
		},
		Targets: ir.TargetsIR{
			TSEnabled:     cfg.TSEnabled(),
			PortalEnabled: cfg.PortalEnabled(),
			SDKPkg:        cfg.Targets.TS.SDKPkg,
			WebPkg:        cfg.Targets.TS.WebPkg,
			DocsPkg:       cfg.Targets.Portal.DocsPkg,
		},
		Services:     protoIR.Services,
		Modules:      protoIR.Modules,
		ConfigFields: protoIR.ConfigFields,
		Errors:       protoIR.Errors,
		Events:       protoIR.Events,
		PIIFields:    protoIR.PIIFields,
		Tables:       []ir.TableIR{},
		Relations:    []ir.RelationIR{},
	}
	if dbSnap != nil {
		for _, t := range dbSnap.Tables {
			schemaIR.Tables = append(schemaIR.Tables, ir.TableIR{
				Name:        t.Name,
				ColumnCount: len(t.Columns),
			})
		}
		for _, r := range dbSnap.Relations {
			schemaIR.Relations = append(schemaIR.Relations, ir.RelationIR{
				Table:         r.Table,
				Columns:       append([]string(nil), r.Columns...),
				ParentTable:   r.ParentTable,
				ParentColumns: append([]string(nil), r.ParentColumns...),
			})
		}
	}
	return schemaIR, nil
}

func titleCaseWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func copyAndEnrichOpenAPI(src, dst string, cfg *ProjectConfig) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return copyFile(src, dst)
	}
	info, _ := doc["info"].(map[string]any)
	if info == nil {
		info = map[string]any{}
		doc["info"] = info
	}
	title, _ := info["title"].(string)
	if title == "" || title == "API" {
		info["title"] = titleCaseWord(cfg.Name) + " API"
		info["description"] = "Schema-First OpenAPI 3.1 specification generated from Protobuf contracts."
	}
	if servers, ok := doc["servers"].([]any); !ok || len(servers) == 0 {
		doc["servers"] = []map[string]any{
			{
				"url":         fmt.Sprintf("http://localhost:%d", cfg.Deploy.BackendPort),
				"description": cfg.Name + " Local Server",
			},
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return copyFile(src, dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, out, 0o644)
}

func fileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
func dirExists(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }

func copyGlob(srcDir, pattern, destDir string) error {
	matches, err := filepath.Glob(filepath.Join(srcDir, pattern))
	if err != nil {
		return err
	}
	for _, m := range matches {
		if err := copyFile(m, filepath.Join(destDir, filepath.Base(m))); err != nil {
			return err
		}
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	_, err = io.Copy(out, in)
	return err
}
