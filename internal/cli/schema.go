package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

// materializeSchemaDir copies source-of-truth files from schemaDir into outDir and
// bootstraps the Kratos v3 skeleton and sf/v1/options.proto without modifying schemaDir.
func materializeSchemaDir(schemaDir, outDir string, cfg *ProjectConfig) error {
	if err := checkModelDestination(schemaDir, outDir); err != nil {
		return err
	}
	if err := checkProtoLayout(outDir); err != nil {
		return err
	}
	if cfg.DB == dbNone && !cfg.inferredNoDB && cfg.Target != targetTypeScript && dirExists(filepath.Join(outDir, "internal", "data", "sql")) {
		return fmt.Errorf("db: none cannot reuse SQL output at %s, select a clean --out directory", outDir)
	}
	// Do not mix Node handlers with an existing Go application, or the
	// reverse. Check before syncing, so refusal cannot change the input set.
	if fileExists(filepath.Join(outDir, "sf.yaml")) || fileExists(filepath.Join(outDir, "go.mod")) {
		existing, err := LoadConfig(outDir)
		if err != nil {
			return err
		}
		if !cfg.dbOverride && (cfg.inferredNoDB || cfg.protoOnly) && serverDB(existing.DB) && !dirExists(filepath.Join(schemaDir, "schema", "sql")) {
			cfg.DB, cfg.inferredNoDB, cfg.dbOverride = existing.DB, false, true
		}
		if existing.DB != cfg.DB && (serverDB(existing.DB) || serverDB(cfg.DB)) {
			return fmt.Errorf("output %s uses %s, select a different --out for %s", outDir, existing.DB, cfg.DB)
		}
		if existing.Target != cfg.Target {
			return fmt.Errorf("output %s already targets %s, select a different --out for %s", outDir, existing.Target, cfg.Target)
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	schemaAPI := filepath.Join(schemaDir, sourceProtoPaths(schemaDir).api)
	if !dirExists(schemaAPI) && !hasCRUDModels(schemaDir) {
		return fmt.Errorf("schema-only directory %s is missing %s/", schemaDir, protoPaths(schemaDir).api)
	}
	schemaSQL := filepath.Join(schemaDir, "schema", "sql")
	if cfg.Target != targetTypeScript && cfg.DB != dbNone && !serverDB(cfg.DB) && !cfg.inferredNoDB && !dirExists(schemaSQL) {
		return fmt.Errorf("db: %s requires migrations in %s, use db: none for services without SQL", cfg.DB, migrationDir(schemaDir))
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
	if cfg.Target != targetTypeScript && (cfg.protoOnly || cfg.inferredNoDB) {
		if err := resolveModelDefaults(outDir, cfg); err != nil {
			return err
		}
	}
	if cfg.hasTypeScript() {
		if err := copyWebSources(schemaDir, outDir, cfg); err != nil {
			return err
		}
	}
	if cfg.Target != targetTypeScript {
		if err := syncConfigProtos(schemaDir, outDir, cfg); err != nil {
			return fmt.Errorf("sync configuration schema: %w", err)
		}

		index := filepath.Join(schemaDir, "web", "index.html")
		if !cfg.hasTypeScript() && fileExists(index) {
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
		if !cfg.hasTypeScript() && dirExists(webDist) {
			if err := copyDirRecursive(webDist, filepath.Join(outDir, "internal", "server", "webdist")); err != nil {
				return fmt.Errorf("copy %s: %w", cfg.Web.DistDir, err)
			}
		}

		bindings := filepath.Join(schemaDir, "schema", "bindings")
		business := cfg.Codegen.BusinessDir
		if business == "" && dirExists(bindings) {
			business = filepath.Join("out", cfg.Name)
		}
		if business != "" {
			if err := copyBusinessSources(filepath.Join(schemaDir, business), outDir); err != nil {
				return err
			}
		}
		if dirExists(bindings) {
			if err := copyDirRecursive(bindings, filepath.Join(outDir, "schema", "bindings")); err != nil {
				return err
			}
		}
	}
	if cfg.Target != targetTypeScript && dirExists(schemaSQL) {
		// Check the source before copying. An old output must not supply a
		// missing checksum or hide a deleted migration.
		if err := checkHistory(migrationDir(schemaDir)); err != nil {
			return err
		}
		if dirExists(filepath.Join(schemaSQL, "schema")) {
			return fmt.Errorf("legacy schema/sql/schema detected: move DDL into versioned migrations before generating")
		}
		if err := copyDirRecursive(schemaSQL, filepath.Join(outDir, "internal", "data", "sql")); err != nil {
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
		if ct.TemplateDir == "" {
			continue
		}
		srcCustom := filepath.Join(schemaDir, filepath.FromSlash(ct.TemplateDir))
		dstCustom := filepath.Join(outDir, filepath.FromSlash(ct.TemplateDir))
		if dirExists(srcCustom) && !dirExists(dstCustom) {
			if err := copyDirRecursive(srcCustom, dstCustom); err != nil {
				return fmt.Errorf("copy custom template %s: %w", ct.TemplateDir, err)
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
		if cfg.dbOverride || (cfg.DB == dbNone && cfg.Target != targetTypeScript) {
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

	if cfg.Target == targetTypeScript {
		if err := installTypeScriptScaffold(outDir, projectTemplateData{Name: cfg.Name, Target: cfg.Target}, false); err != nil {
			return err
		}
		return prepareAPIWorkspace(outDir, "generated.local")
	}
	if err := bootstrapSkeleton(outDir, cfg, false); err != nil {
		return err
	}
	if err := SyncCompileTimeProtos(outDir, cfg.GoModule); err != nil {
		return err
	}
	return nil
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

func copyDirRecursive(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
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

func copyBusinessSources(source, destination string) error {
	for _, dir := range []string{"internal/biz", "integration"} {
		from := filepath.Join(source, dir)
		to := filepath.Join(destination, dir)
		if from == to || !dirExists(from) {
			continue
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || strings.HasSuffix(entry.Name(), "_gen.go") || strings.HasSuffix(entry.Name(), "_gen_test.go") {
				continue
			}
			target := filepath.Join(to, entry.Name())
			if fileExists(target) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(from, entry.Name()))
			if err != nil {
				return err
			}
			if bytes.HasPrefix(raw, []byte("// Code generated")) {
				continue
			}
			if err = os.MkdirAll(to, 0755); err != nil {
				return err
			}
			if err = os.WriteFile(target, raw, 0644); err != nil {
				return err
			}
		}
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
