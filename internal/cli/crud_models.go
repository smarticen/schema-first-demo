package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"schema-first-demo/internal/codegen"
)

const (
	crudModels  = "proto/model"
	modelConfig = "buf.model.yaml"
)

// The authoring module is separate from the public API. Its messages are
// compiler inputs and should never be registered as a second copy of the DTOs.
func hasCRUDModels(root string) bool {
	return dirExists(filepath.Join(root, crudModels))
}

// Buf runs the same portable plugin used by standalone protoc builds. Only
// publish a complete response. A handwritten contract in proto/api is never
// replaced by the plugin, nor can removing a model delete a locally edited API.
func expandCRUDModels(root string, cfg *ProjectConfig, env []string) error {
	return modelRunner(runCmd).expandCRUDModels(root, cfg, env)
}

func (run modelRunner) expandCRUDModels(root string, cfg *ProjectConfig, env []string) error {
	if !hasCRUDModels(root) && !fileExists(filepath.Join(root, crudContracts)) {
		return nil
	}
	stage, err := os.MkdirTemp("", "sf-crud-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	files, err := protoDigests(os.DirFS(filepath.Join(root, crudModels)), nil)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(files) > 0 {
		dir := modelTemplateDir(root, cfg)
		if config := filepath.Join(root, modelConfig); !fileExists(config) {
			raw, err := codegen.RenderTemplate(dir, "proto/buf.model.yaml.tmpl", nil)
			if err != nil {
				return err
			}
			if err := os.WriteFile(config, raw, 0644); err != nil {
				return err
			}
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		data := struct{ Executable, TemplateDir string }{Executable: filepath.ToSlash(exe)}
		if dirExists(dir) {
			data.TemplateDir = filepath.ToSlash(dir)
		}
		plan, err := codegen.RenderTemplate(dir, "proto/buf.gen.model.yaml.tmpl", data)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "[%s] Generating CRUD contracts from %s...\n", cfg.Name, crudModels)
		if err = run(root, env, "buf", "generate", crudModels, "--config", modelConfig, "--template", string(plan), "--output", stage); err != nil {
			return err
		}
	}
	return syncProtoTree(stage, root, standardProto.api, crudContracts)
}
