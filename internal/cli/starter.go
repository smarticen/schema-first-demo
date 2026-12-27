package cli

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

// Empty models infer db: none until their first SQL migration. This allows
// internal workers to compile without a database or any application artifacts.
func initializeSchema(root string, data projectTemplateData, resource bool) error {
	if err := os.MkdirAll(filepath.Join(root, standardProto.api), 0755); err != nil {
		return err
	}
	model := map[string]string{"name": data.Name}
	if data.Target != "" {
		model["target"] = data.Target
	}
	if data.Target != targetTypeScript {
		model["go_module"] = data.GoModule
		if resource || data.DB != "sqlite" {
			model["db"] = data.DB
		}
	} else if serverDB(data.DB) {
		model["db"] = data.DB
	}
	raw, err := yaml.Marshal(model)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "sf.yaml"), raw, 0644)
}

// A new resource application owns its initial contract and migration. Subsequent
// generations read only Protobuf descriptors, never the original CLI flags.
func newResourceApp(root string, data projectTemplateData, name, fields string) error {
	if fields == "" {
		fields = "title:string,content:string"
	}
	cfg := &ProjectConfig{Name: data.Name, Target: data.Target, GoModule: data.GoModule, DB: data.DB}
	applyConfigDefaults(cfg)
	spec, err := makeResourceSpec(cfg, name, fields, true)
	if err != nil {
		return err
	}
	if len(spec.Fields) == 0 {
		return fmt.Errorf("--resource requires at least one field")
	}
	if strings.HasPrefix(spec.Table, "sqlite_") {
		return fmt.Errorf("SQLite reserves table names beginning with sqlite_")
	}
	spec.Starter = true
	data.Resource, data.ResourceType, data.Todo = spec.Name, spec.Type, false
	files, err := resourceContracts(root, cfg, spec)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, f.body, 0644); err != nil {
			return err
		}
	}
	if fileExists(filepath.Join(root, "sf.yaml")) && isSchemaOnlyDir(root) {
		if cfg.Target == targetTypeScript || serverDB(cfg.DB) {
			return nil
		}
		return initialResourceMigration(root, spec)
	}
	if cfg.Target == targetTypeScript {
		if err := newTypeScriptApp(root, data); err != nil {
			return err
		}
	} else {
		if err := newGoResourceApp(root, data, spec); err != nil {
			return err
		}
	}
	if !cfg.hasTypeScript() {
		return nil
	}
	return installResourceWeb(root, cfg, spec.Type)
}

// A schema-only model gets the same initial application as sf new. Keep
// existing UI sources and application-owned authentication hooks intact.
func installStarter(root string, cfg *ProjectConfig, arch *archir.Architecture) error {
	selected, err := codegen.StarterResources(arch, cfg.language())
	if err != nil {
		return err
	}
	if len(selected) == 0 {
		return nil
	}
	data := projectTemplateData{Name: cfg.Name, Target: cfg.Target, GoModule: cfg.GoModule, DB: cfg.DB, Resource: selected[0].Name, ResourceType: selected[0].Type}
	if cfg.Target != targetTypeScript && !fileExists(filepath.Join(root, "schema", "bindings", "app.yaml")) {
		for _, rel := range []string{"internal/server/hooks.go", "README.md"} {
			dest := filepath.Join(root, rel)
			if fileExists(dest) {
				continue
			}
			raw, err := templates.FS.ReadFile("kratos-layout/" + rel + ".tmpl")
			if err != nil {
				return err
			}
			if err := writeTemplateFile(dest, raw, true, data, "", rel); err != nil {
				return err
			}
		}
	}
	if !cfg.hasTypeScript() {
		return nil
	}
	web := filepath.Join(root, cfg.Web.Dir)
	if cfg.Target == targetTypeScript && serverDB(cfg.DB) {
		if err := copyEmbeddedOnce("resource/drivers/"+cfg.DB+"/package.json", filepath.Join(web, "server", "db", cfg.DB, "package.json")); err != nil {
			return err
		}
	}
	if fileExists(filepath.Join(web, "package.json")) {
		// A CRUD contract can be introduced after the initial
		// application. Its generated handlers still need their database
		// implementation. Keep existing UI, config and handlers intact.
		server := filepath.Join(web, "server")
		if cfg.Target == targetTypeScript && !fileExists(filepath.Join(server, "resource.ts")) {
			return copyLayoutOnce("resource/node/server", server)
		}
		return nil
	}
	title := selected[0].Title
	if len(selected) > 1 {
		title = cfg.Name
	}
	return installResourceWeb(root, cfg, title)
}

func installResourceWeb(root string, cfg *ProjectConfig, title string) error {
	web := filepath.Join(root, cfg.Web.Dir)
	if err := installWebAssets(root, cfg.Web.Dir, cfg.Target == targetTypeScript); err != nil {
		return err
	}
	if err := copyLayoutOnce("resource/web", web); err != nil {
		return err
	}
	if cfg.Target == targetTypeScript {
		if err := copyLayoutOnce("resource/node", web); err != nil {
			return err
		}
		if err := copyEmbeddedOnce("resource/README.md", filepath.Join(root, "README.md")); err != nil {
			return err
		}
	}
	// Use a valid title before first paint. The running UI uses the schema label.
	if fileExists(filepath.Join(web, "index.html")) {
		return nil
	}
	page, err := template.ParseFS(templates.FS, "resource/index.html.tmpl")
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err := page.Execute(&html, title); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(web, "index.html"), html.Bytes(), 0644)
}

func copyLayoutOnce(src, dst string) error {
	return fs.WalkDir(templates.FS, src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(path, src+"/")
		return copyEmbeddedOnce(path, filepath.Join(dst, filepath.FromSlash(rel)))
	})
}
