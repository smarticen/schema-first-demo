package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/plugin/sfcrud"
	"schema-first-demo/internal/plugin/sftypescript"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
)

// Leave storage unspecified on a blank project until the application declares
// its resources or supplies a migration.
func initializeSchema(root string, data projectTemplateData) error {
	if err := os.MkdirAll(filepath.Join(root, standardProto.api), 0755); err != nil {
		return err
	}
	model := map[string]string{"name": data.Name}
	if data.Target != "" {
		model["target"] = data.Target
	}
	if backend.Lookup(data.Target).GoModule() {
		model["go_module"] = data.GoModule
	}
	if data.DB != "" {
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
		fields = sfcrud.DefaultFields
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
	spec.Starter = true
	data.Resources = []*resourceSpec{&spec}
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
		if cfg.plan().NodeServer() || serverDB(cfg.DB) {
			return nil
		}
		return initialResourceMigration(root, spec)
	}
	if cfg.plan().NodeServer() {
		if err := newTypeScriptApp(root, data); err != nil {
			return err
		}
	} else {
		if err := newGoResourceApp(root, data, spec); err != nil {
			return err
		}
	}
	if !cfg.plan().TypeScript() || cfg.separateModule() {
		return nil
	}
	return installResourceWeb(root, cfg)
}

// A schema-only model gets the same initial application as sf new. Keep
// existing UI sources and application-owned authentication hooks intact.
func installStarter(root string, cfg *ProjectConfig, resources []*resourceSpec) error {
	if len(resources) == 0 {
		return nil
	}
	if cfg.plan().GoModule() && !fileExists(filepath.Join(root, "schema", "bindings", "app.yaml")) {
		data := projectTemplateData{Name: cfg.Name, Target: cfg.Target, GoModule: cfg.GoModule, DB: cfg.DB, Resources: resources}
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
	if !cfg.plan().TypeScript() || cfg.separateModule() {
		return nil
	}
	web := filepath.Join(root, cfg.Web.Dir)
	if cfg.plan().NodeServer() && serverDB(cfg.DB) {
		if err := copyEmbeddedOnce("resource/drivers/"+cfg.DB+"/package.json", filepath.Join(web, "server", "db", cfg.DB, "package.json")); err != nil {
			return err
		}
	}
	if fileExists(filepath.Join(web, "package.json")) {
		// A CRUD contract can be introduced after the initial
		// application. Its generated handlers still need their database
		// implementation. Keep existing UI, config and handlers intact.
		server := filepath.Join(web, "server")
		if cfg.plan().NodeServer() && !fileExists(filepath.Join(server, "resource.ts")) {
			return copyLayoutOnce("resource/node/server", server)
		}
		return nil
	}
	return installResourceWeb(root, cfg)
}

func installResourceWeb(root string, cfg *ProjectConfig) error {
	layout := sftypescript.WebLayout{
		Name: cfg.Name, View: sftypescript.CRUD, Node: cfg.plan().NodeServer(), DB: cfg.DB,
	}
	if err := installWebLayout(root, cfg.Web.Dir, layout); err != nil {
		return err
	}
	if layout.Node {
		return copyEmbeddedOnce("resource/README.md", filepath.Join(root, "README.md"))
	}
	return nil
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
