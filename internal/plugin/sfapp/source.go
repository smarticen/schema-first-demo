package sfapp

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin/sfgo"

	"go.yaml.in/yaml/v3"
)

// source is a read-only application tree. Unlike project, it never supplies
// previous generator output, manifests or a deployment database.
func (cfg *Config) loadSource() error {
	if !validName(cfg.Source) || cfg.Project != "" || !cfg.plan.GoModule() {
		return fmt.Errorf("source requires a local application directory, a Go backend and no project option")
	}
	raw, err := os.ReadFile(filepath.Join(cfg.Source, "sf.yaml"))
	if err != nil {
		return err
	}
	var app struct {
		Target   string
		Name     string
		GoModule string `yaml:"go_module"`
		DB       string
		Codegen  sfgo.CodegenConfig
	}
	if err := yaml.Unmarshal(raw, &app); err != nil {
		return err
	}
	if app.Target == "" {
		app.Target = backend.Go
	}
	if app.Target != cfg.Target || app.GoModule == "" {
		return fmt.Errorf("source requires a matching target and go_module in sf.yaml")
	}
	if (cfg.Name != "" && cfg.Name != app.Name) || (cfg.GoModule != "" && cfg.GoModule != app.GoModule) || (cfg.DB != "" && cfg.DB != app.DB) {
		return fmt.Errorf("source settings conflict with sf.yaml")
	}
	if app.Codegen.BusinessDir != "" {
		if err := sfgo.ValidateBusinessDir(app.Codegen.BusinessDir); err != nil {
			return err
		}
		cfg.moduleOnly = true
	}
	if cfg.plan.Web && !cfg.moduleOnly {
		return fmt.Errorf("fullstack source requires codegen.business_dir")
	}
	cfg.Name, cfg.GoModule, cfg.DB, cfg.codegen = app.Name, app.GoModule, app.DB, app.Codegen

	if dir := cfg.codegen.TemplateDir; dir != "" && cfg.TemplateDir == "" {
		if !validName(dir) {
			return fmt.Errorf("invalid codegen.template_dir %q", dir)
		}
		cfg.TemplateDir = filepath.Join(cfg.Source, dir)
	}
	for _, ct := range cfg.codegen.Custom {
		if !validName(ct.Out) {
			return fmt.Errorf("invalid custom template path for %q", ct.Name)
		}
		if (ct.TemplateDir == "") == (ct.Preset == "") {
			return fmt.Errorf("custom template %q requires exactly one of template_dir or preset", ct.Name)
		}
		if ct.TemplateDir != "" && !validName(ct.TemplateDir) {
			return fmt.Errorf("invalid custom template path for %q", ct.Name)
		}
	}
	return nil
}

// Only the application owns its versioned SQLite migrations.
func (cfg Config) sourceSQL() bool { return cfg.Source != "" && cfg.DB == "sqlite" }

// Copy only declared inputs to private staging. Neither web/dist nor node_modules
// from the checkout participates in the build.
func (cfg Config) stageSource(root string) error {
	src, err := os.OpenRoot(cfg.Source)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	tree := src.FS()
	for _, file := range []string{"proto/conf/conf.proto", "schema/bindings/app.yaml"} {
		body, err := fs.ReadFile(tree, file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := writeFile(root, file, body); err != nil {
			return err
		}
	}
	if cfg.sourceSQL() {
		if err := copySourceTree(tree, "schema/sql/migrations", root, sqlRoot+"/migrations"); err != nil {
			return err
		}
		if err := copySourceTree(tree, "schema/sql/queries", root, sqlRoot+"/queries"); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, ct := range cfg.codegen.Custom {
		if ct.TemplateDir == "" {
			continue
		}
		if err := copySourceTree(tree, ct.TemplateDir, root, ct.TemplateDir); err != nil {
			return err
		}
	}
	return nil
}

func copySourceTree(src fs.FS, from, root, to string) error {
	return fs.WalkDir(src, from, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected application input %s", name)
		}
		raw, err := fs.ReadFile(src, name)
		if err != nil {
			return err
		}
		return writeFile(root, path.Join(to, strings.TrimPrefix(name, from)), raw)
	})
}
