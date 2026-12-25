package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"schema-first-demo/templates"
)

// isSchemaOnlyDir reports whether absDir holds only source-of-truth schema definitions
// (has schema/ without a materialized api/ or go.mod at its root).
func isSchemaOnlyDir(absDir string) bool {
	return dirExists(filepath.Join(absDir, "schema")) &&
		!dirExists(filepath.Join(absDir, "api")) &&
		!fileExists(filepath.Join(absDir, "go.mod"))
}

// materializeSchemaDir copies source-of-truth files from schemaDir into outDir and
// bootstraps the Kratos v3 skeleton and sf/v1/options.proto without modifying schemaDir.
func materializeSchemaDir(schemaDir, outDir string, cfg *ProjectConfig) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	schemaAPI := filepath.Join(schemaDir, "schema", "api")
	if !dirExists(schemaAPI) {
		return fmt.Errorf("schema-only directory %s is missing schema/api/", schemaDir)
	}
	if err := copyDirRecursive(schemaAPI, filepath.Join(outDir, "api")); err != nil {
		return fmt.Errorf("copy schema/api: %w", err)
	}

	schemaConf := filepath.Join(schemaDir, "schema", "conf")
	outConf := filepath.Join(outDir, "internal", "conf")
	if dirExists(schemaConf) {
		if err := copyDirRecursive(schemaConf, outConf); err != nil {
			return fmt.Errorf("copy schema/conf: %w", err)
		}
	} else {
		raw, err := fs.ReadFile(templates.FS, "kratos-layout/internal/conf/conf.proto.tmpl")
		if err != nil {
			return fmt.Errorf("read default conf.proto template: %w", err)
		}
		data := projectTemplateData{
			Name:     cfg.Name,
			GoModule: cfg.GoModule,
			DB:       cfg.DB,
		}
		if err := writeTemplateFile(filepath.Join(outConf, "conf.proto"), raw, true, data, "", "internal/conf/conf.proto"); err != nil {
			return fmt.Errorf("render default conf.proto: %w", err)
		}
	}

	index := filepath.Join(schemaDir, "web", "index.html")
	if fileExists(index) {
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
	if dirExists(webDist) {
		if err := copyDirRecursive(webDist, filepath.Join(outDir, "internal", "server", "webdist")); err != nil {
			return fmt.Errorf("copy %s: %w", cfg.Web.DistDir, err)
		}
	}

	bindings := filepath.Join(schemaDir, "schema", "bindings")
	if dirExists(bindings) {
		if err := copyBusinessSources(filepath.Join(schemaDir, "out", cfg.Name), outDir); err != nil {
			return err
		}
		if err := copyDirRecursive(bindings, filepath.Join(outDir, "schema", "bindings")); err != nil {
			return err
		}
	}
	schemaSQL := filepath.Join(schemaDir, "schema", "sql")
	if dirExists(schemaSQL) {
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

	schemaTemplates := filepath.Join(schemaDir, "schema", "templates")
	if dirExists(schemaTemplates) {
		if err := copyDirRecursive(schemaTemplates, filepath.Join(outDir, ".sf", "templates")); err != nil {
			return fmt.Errorf("copy schema/templates: %w", err)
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
		if err := os.WriteFile(dstYAML, raw, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", dstYAML, err)
		}
	} else if !fileExists(dstYAML) {
		sfCfg := fmt.Sprintf("name: %s\ngo_module: %s\ndb: %s\ncodegen:\n  template_dir: .sf/templates\n", cfg.Name, cfg.GoModule, cfg.DB)
		if err := os.WriteFile(dstYAML, []byte(sfCfg), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", dstYAML, err)
		}
	}

	if err := BootstrapSkeleton(outDir, cfg); err != nil {
		return err
	}
	if err := SyncCompileTimeProtos(outDir, cfg.GoModule); err != nil {
		return err
	}
	return nil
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
			if !entry.Type().IsRegular() {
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
