package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
	"schema-first-demo/internal/plugin/sfapp"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

// materializeSchemaDir copies source-of-truth files from schemaDir into outDir and
// bootstraps the Kratos v3 skeleton and sf/v1/options.proto without modifying schemaDir.
func materializeSchemaDir(schemaDir, outDir string, cfg *ProjectConfig) error {
	if err := checkModelDestination(schemaDir, outDir); err != nil {
		return err
	}
	plan := cfg.plan()
	var business string
	if rel := cfg.Codegen.BusinessDir; rel != "" {
		business = filepath.Join(schemaDir, rel)
		if err := checkBusinessDestination(business, outDir); err != nil {
			return err
		}
	}
	if err := checkProtoLayout(outDir); err != nil {
		return err
	}
	if cfg.DB == dbNone && !cfg.inferredNoDB && plan.GoModule() && dirExists(filepath.Join(outDir, "internal", "data", "sql")) {
		return fmt.Errorf("db: none cannot reuse SQL output at %s, select a clean --out directory", outDir)
	}
	// Do not mix Node handlers with an existing Go application, or the
	// reverse. Check before syncing, so refusal cannot change the input set.
	if fileExists(filepath.Join(outDir, "sf.yaml")) || fileExists(filepath.Join(outDir, "go.mod")) {
		existing, err := LoadConfig(outDir)
		if err != nil {
			return err
		}
		if !cfg.dbOverride && (cfg.inferredNoDB && cfg.DB == dbNone || cfg.protoOnly) && serverDB(existing.DB) && !dirExists(filepath.Join(schemaDir, "schema", "sql")) {
			cfg.DB, cfg.inferredNoDB, cfg.dbOverride = existing.DB, false, true
		}
		if existing.DB != cfg.DB && (serverDB(existing.DB) || serverDB(cfg.DB)) {
			return fmt.Errorf("output %s uses %s, select a different --out for %s", outDir, existing.DB, cfg.DB)
		}
		if existing.Target != cfg.Target {
			return fmt.Errorf("output %s already targets %s, select a different --out for %s", outDir, existing.Target, cfg.Target)
		}
		if business != "" && plan.GoModule() && existing.GoModule != cfg.GoModule {
			return fmt.Errorf("output %s belongs to module %s, select a different --out for %s", outDir, existing.GoModule, cfg.GoModule)
		}
	}
	if ok, err := hasModelInput(schemaDir); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("empty model in %s: add a .proto file under proto/model/ or proto/api/ before generating", schemaDir)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	schemaSQL := filepath.Dir(cfg.migrationDir(schemaDir))
	if plan.GoModule() && cfg.DB != dbNone && !serverDB(cfg.DB) && !cfg.inferredNoDB && !dirExists(schemaSQL) {
		return fmt.Errorf("db: %s requires migrations in %s, use db: none for services without SQL", cfg.DB, cfg.migrationDir(schemaDir))
	}
	if err := syncModelInputs(schemaDir, outDir); err != nil {
		return fmt.Errorf("copy model inputs from %s: %w", schemaDir, err)
	}

	schemaTemplates := filepath.Join(schemaDir, "schema", "templates")
	if dirExists(schemaTemplates) {
		if err := copyDirRecursive(schemaTemplates, filepath.Join(outDir, ".sf", "templates")); err != nil {
			return fmt.Errorf("copy schema/templates: %w", err)
		}
	}
	if cfg.protoOnly {
		if err := initSourceModule(outDir, cfg); err != nil {
			return err
		}
	}
	// Resolving defaults needs the expanded contracts before the skeleton
	// can be selected. Other targets prepare them once after bootstrapping.
	resolveDefaults := plan.GoModule() && (cfg.protoOnly || cfg.inferredNoDB)
	if resolveDefaults {
		if err := resolveModelDefaults(outDir, cfg); err != nil {
			return err
		}
	}
	if plan.TypeScript() && !cfg.separateModule() {
		if err := copyWebSources(schemaDir, outDir, cfg); err != nil {
			return err
		}
	}
	if plan.GoModule() {
		if err := syncConfigProtos(schemaDir, outDir, cfg); err != nil {
			return fmt.Errorf("sync configuration schema: %w", err)
		}

		index := filepath.Join(schemaDir, "web", "index.html")
		if business == "" && !plan.TypeScript() && fileExists(index) {
			raw, err := os.ReadFile(index)
			if err != nil {
				return err
			}
			dst := filepath.Join(outDir, "internal", "server")
			if err := os.MkdirAll(dst, 0755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dst, "index.html"), raw, 0644); err != nil {
				return err
			}
		}

		webDist := filepath.Join(schemaDir, filepath.FromSlash(cfg.Web.DistDir))
		if business == "" && !plan.TypeScript() && dirExists(webDist) {
			if err := copyDirRecursive(webDist, filepath.Join(outDir, "internal", "server", "webdist")); err != nil {
				return fmt.Errorf("copy %s: %w", cfg.Web.DistDir, err)
			}
		}

		bindings := filepath.Join(schemaDir, "schema", "bindings")
		if dirExists(bindings) {
			binding, err := codegen.ReadBindings(schemaDir)
			if err != nil {
				return err
			}
			cfg.sqlInputs, err = sfapp.StageSQLC(schemaDir, cfg.DB, outDir, binding)
			if err != nil {
				return err
			}
			if err := copyDirRecursive(bindings, filepath.Join(outDir, "schema", "bindings")); err != nil {
				return err
			}
		}
	}
	if plan.GoModule() && dirExists(schemaSQL) {
		// Check the source before copying. An old output must not supply a
		// missing checksum or hide a deleted migration.
		// A query-only server source uses the CRUD model's initial migration.
		original := cfg.migrationDir(schemaDir)
		dir, cleanup, err := migration.MaterializedHistory(original)
		if err != nil {
			return err
		}
		defer cleanup()
		if !serverDB(cfg.DB) || dirExists(dir) || !dirExists(filepath.Join(schemaSQL, "queries")) {
			if err := checkHistory(dir); err != nil {
				return err
			}
		}
		if dirExists(filepath.Join(schemaSQL, "schema")) {
			return fmt.Errorf("legacy schema/sql/schema detected: move DDL into versioned migrations before generating")
		}
		target := filepath.Join(outDir, "internal", "data", "sql")
		if dir != original {
			if err := copyDirRecursive(dir, filepath.Join(target, "migrations")); err != nil {
				return err
			}
		}
		if err := copyTreeExcept(schemaSQL, target, dir != original); err != nil {
			return fmt.Errorf("copy schema/sql: %w", err)
		}
	}

	customTemplates := filepath.Join(schemaDir, "schema", "custom_templates")
	if dirExists(customTemplates) {
		if err := copyDirRecursive(customTemplates, filepath.Join(outDir, "schema", "custom_templates")); err != nil {
			return fmt.Errorf("copy schema/custom_templates: %w", err)
		}
	}
	for _, ct := range cfg.Codegen.Custom {
		if ct.TemplateDir != "" {
			srcCustom := filepath.Join(schemaDir, filepath.FromSlash(ct.TemplateDir))
			dstCustom := filepath.Join(outDir, filepath.FromSlash(ct.TemplateDir))
			if dirExists(srcCustom) && !dirExists(dstCustom) {
				if err := copyDirRecursive(srcCustom, dstCustom); err != nil {
					return fmt.Errorf("copy custom template %s: %w", ct.TemplateDir, err)
				}
			}
		}
		for _, dataFile := range []string{ct.Data, ct.DataSchema} {
			if dataFile == "" {
				continue
			}
			srcFile := filepath.Join(schemaDir, filepath.FromSlash(dataFile))
			dstFile := filepath.Join(outDir, filepath.FromSlash(dataFile))
			raw, err := os.ReadFile(srcFile)
			if err != nil {
				return fmt.Errorf("copy custom template data %s: %w", dataFile, err)
			}
			if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dstFile, raw, 0o644); err != nil {
				return fmt.Errorf("write custom template data %s: %w", dataFile, err)
			}
		}
	}

	srcYAML := filepath.Join(schemaDir, "sf.yaml")
	dstYAML := filepath.Join(outDir, "sf.yaml")
	if fileExists(srcYAML) {
		raw, err := os.ReadFile(srcYAML)
		if err != nil {
			return fmt.Errorf("read %s: %w", srcYAML, err)
		}
		if cfg.targetOverride {
			raw, err = withProjectSetting(raw, "target", cfg.Target)
			if err != nil {
				return fmt.Errorf("materialize %s: %w", srcYAML, err)
			}
		}
		// A standalone app no longer has schema/sql as a discriminator. Persist
		// the inferred mode without rewriting the user's source or dropping keys.
		if cfg.dbOverride || (cfg.DB == dbNone && plan.GoModule()) {
			raw, err = withProjectSetting(raw, "db", cfg.DB)
			if err != nil {
				return fmt.Errorf("materialize %s: %w", srcYAML, err)
			}
		}
		if err := os.WriteFile(dstYAML, raw, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", dstYAML, err)
		}
	} else if !fileExists(dstYAML) {
		data := projectTemplateData{Name: cfg.Name, Target: cfg.Target, GoModule: cfg.GoModule, DB: cfg.DB}
		if err := configureLayoutTarget(outDir, data); err != nil {
			return err
		}
	}

	if plan.NodeServer() {
		if err := installTypeScriptScaffold(outDir, projectTemplateData{Name: cfg.Name, Target: cfg.Target}, false); err != nil {
			return err
		}
	} else if err := bootstrapSkeleton(outDir, cfg, false); err != nil {
		return err
	}
	if resolveDefaults {
		// The Go module may have been inferred from a go_package option.
		return SyncCompileTimeProtos(outDir, cfg.GoModule)
	}
	return prepareModelWorkspace(outDir, cfg, buildToolEnv())
}

func withProjectSetting(raw []byte, key, value string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("sf.yaml must be a mapping")
	}
	root := doc.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			if root.Content[i+1].Value == value {
				return raw, nil
			}
			root.Content[i+1].SetString(value)
			return yaml.Marshal(&doc)
		}
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Value: value})
	return yaml.Marshal(&doc)
}

func copyDirRecursive(src, dst string) error { return copyTreeExcept(src, dst, false) }
func copyTreeExcept(src, dst string, skipMigrations bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if skipMigrations && rel == "migrations" {
			return filepath.SkipDir
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}

// Generation can run before the application is written. Resolve existing
// ancestors of both trees so a symlink cannot alias the output to the source.
func resolveDestination(path string) (string, error) {
	for parent := path; ; parent = filepath.Dir(parent) {
		resolved, err := filepath.EvalSymlinks(parent)
		if os.IsNotExist(err) && parent != filepath.Dir(parent) {
			continue
		}
		if err != nil {
			return "", err
		}
		tail, err := filepath.Rel(parent, path)
		if err != nil {
			return "", err
		}
		return filepath.Join(resolved, tail), nil
	}
}

func checkBusinessDestination(source, out string) error {
	src, err := resolveDestination(source)
	if err != nil {
		return fmt.Errorf("codegen.business_dir: %w", err)
	}
	dst, err := resolveDestination(out)
	if err != nil {
		return err
	}
	inside := func(root, path string) bool {
		rel, err := filepath.Rel(root, path)
		return err == nil && filepath.IsLocal(rel)
	}
	if inside(src, dst) || inside(dst, src) {
		return fmt.Errorf("codegen.business_dir %s overlaps output %s", source, out)
	}
	return nil
}

// copyWebSources leaves dependencies, generated clients and local credentials
// out of the materialized workspace.
func copyWebSources(src, dst string, cfg *ProjectConfig) error {
	if fileExists(filepath.Join(src, tsPlan)) {
		body, err := os.ReadFile(filepath.Join(src, tsPlan))
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dst, tsPlan), body, 0644); err != nil {
			return err
		}
	}
	from, to := filepath.Join(src, cfg.Web.Dir), filepath.Join(dst, cfg.Web.Dir)
	if !dirExists(from) {
		return nil
	}
	if strings.HasPrefix(dst+string(filepath.Separator), from+string(filepath.Separator)) {
		return fmt.Errorf("output cannot be inside %s", from)
	}
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "dist", ".build", ".git", ".cache":
				return fs.SkipDir
			}
			if filepath.ToSlash(rel) == "src/gen" || filepath.ToSlash(rel) == "server/gen" || path == filepath.Join(src, cfg.Web.DistDir) {
				return fs.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0755)
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".env") || d.Name() == ".npmrc" {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), body, 0644)
	})
}

// embedWebDist replaces only a previously generated directory, so content-hashed
// bundles from earlier builds are never shipped in the next binary.
func embedWebDist(src, root string) error {
	dest := filepath.Join(root, "internal", "server", "webdist")
	marker := filepath.Join(root, "internal", "server", ".sf-webdist")
	if dirExists(dest) && !fileExists(marker) && !fileExists(filepath.Join(root, ".sf", "webdist")) {
		return fmt.Errorf("refusing to replace unowned assets at %s", dest)
	}
	stage, err := os.MkdirTemp(filepath.Join(root, ".sf"), "dist-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = copyDirRecursive(src, stage); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	previous := stage + "-previous"
	if dirExists(dest) {
		if err := os.Rename(dest, previous); err != nil {
			return err
		}
	}
	if err = os.Rename(stage, dest); err != nil {
		if dirExists(previous) {
			if restore := os.Rename(previous, dest); restore != nil {
				return fmt.Errorf("%w (restore %s: %v)", err, previous, restore)
			}
		}
		return err
	}
	if err := os.RemoveAll(previous); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("sf web build\n"), 0644)
}

// Keep defaults in the same ownership manifest as user-supplied config.
// An existing, untracked configuration in a legacy output belongs to its
// author. Never implicitly replace it with a default from the framework.
func syncConfigProtos(schemaDir, outDir string, cfg *ProjectConfig) error {
	const manifest = ".sf/schema-config.json"
	src, rel := filepath.Join(schemaDir, sourceProtoPaths(schemaDir).conf), protoPaths(outDir).conf
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		return syncProtoTree(src, outDir, rel, manifest)
	}
	if !fileExists(filepath.Join(outDir, manifest)) && fileExists(filepath.Join(outDir, rel, "conf.proto")) {
		return nil
	}
	tmp, err := os.MkdirTemp("", "sf-conf-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	raw, err := fs.ReadFile(templates.FS, "kratos-layout/proto/conf/conf.proto.tmpl")
	if err != nil {
		return err
	}
	data := projectTemplateData{Name: cfg.Name, GoModule: cfg.GoModule, DB: cfg.DB}
	if err := writeTemplateFile(filepath.Join(tmp, "conf.proto"), raw, true, data, "", "proto/conf/conf.proto"); err != nil {
		return err
	}
	return syncProtoTree(tmp, outDir, rel, manifest)
}
