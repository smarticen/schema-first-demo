package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"schema-first-demo/internal/backend"

	"go.yaml.in/yaml/v3"
)

// Export a complete editable layout. Like the Go layout, exported templates
// can be consumed by sf new -r and do not contain generated source.
func exportWebLayout(out, target string) error {
	root, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	plan := backend.Lookup(target)
	if plan.ConnectGo() {
		if err := ExportTemplates(root, true); err != nil {
			return err
		}
	} else {
		if err := installTypeScriptScaffold(root, projectTemplateData{}, true); err != nil {
			return err
		}
		if err := copyEmbeddedOnce("typescript/buf.yaml", filepath.Join(root, "buf.yaml")); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, "sf.yaml.tmpl"), []byte("name: {{.Name}}\ntarget: typescript\n"), 0644); err != nil {
			return err
		}
	}
	if err := installWebAssets(root, "web", plan.NodeServer()); err != nil {
		return err
	}
	fmt.Printf("Exported %s layout to %s\n", target, root)
	return nil
}

// An explicit CLI selection takes precedence over the layout's own target.
// Use a YAML node so unknown application keys and comments survive.
func configureLayoutTarget(root string, data projectTemplateData) error {
	path := filepath.Join(root, "sf.yaml")
	if !fileExists(path) {
		values := map[string]string{"name": data.Name}
		if data.Target != "" {
			values["target"] = data.Target
		}
		if backend.Lookup(data.Target).GoModule() {
			values["go_module"] = data.GoModule
			values["db"] = data.DB
		} else if serverDB(data.DB) {
			values["db"] = data.DB
		}
		body, err := yaml.Marshal(values)
		if err != nil {
			return err
		}
		return os.WriteFile(path, body, 0644)
	}
	if data.Target == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	body, err := withProjectSetting(raw, "target", data.Target)
	if err != nil {
		return fmt.Errorf("invalid layout config %s: %w", path, err)
	}
	if bytes.Equal(raw, body) {
		return nil
	}
	return os.WriteFile(path, body, 0644)
}
