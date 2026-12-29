package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeparateModuleLayerBoundaries(t *testing.T) {
	root, generated := t.TempDir(), t.TempDir()
	cfg := &ProjectConfig{GoModule: "example.org/generated"}
	cfg.Codegen.BusinessDir = "commands"
	app := filepath.Join(root, cfg.Codegen.BusinessDir)
	service := filepath.Join(app, "internal/service")
	if err := os.MkdirAll(service, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte("module example.org/generated/commands\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// No generators, applications or optional tools are needed to detect
	// imports of either module's data layer from a handwritten service.
	for _, dep := range []string{cfg.GoModule, cfg.GoModule + "/commands"} {
		text := "package service\nimport _ \"" + dep + "/internal/data\"\n"
		if err := os.WriteFile(filepath.Join(service, "action.go"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		err := checkProjectLayers(root, generated, cfg, []string{"PATH="})
		if err == nil || !strings.Contains(err.Error(), dep+"/internal/data") {
			t.Errorf("missed dependency on %s: %v", dep, err)
		}
	}
}
