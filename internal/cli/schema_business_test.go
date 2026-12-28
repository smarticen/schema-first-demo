package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func businessProject(t *testing.T, business string) string {
	t.Helper()
	root := t.TempDir()
	config := "name: demo\ngo_module: example.org/demo\ndb: none\n"
	if business != "" {
		config += "codegen:\n  business_dir: " + business + "\n"
	}
	putFixture(t, root, "sf.yaml", config)
	putFixture(t, root, "proto/api/demo/v1/demo.proto", `syntax = "proto3"; package demo.v1; message Entry {}`)
	return root
}

func syncBusinessProject(src, dst string) error {
	cfg, err := LoadConfig(src)
	if err != nil {
		return err
	}
	return materializeSchemaDir(src, dst, cfg)
}

func TestBusinessIsAnIndependentModule(t *testing.T) {
	src, dst := businessProject(t, "src"), t.TempDir()
	putFixture(t, src, "schema/bindings/app.yaml", "application: Application\n")
	for _, name := range []string{"go.mod", "internal/biz/logic.go", "internal/biz/manual.json", "integration/logic_test.go"} {
		putFixture(t, src, "src/"+name, "deliberately invalid")
	}
	if err := syncBusinessProject(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"internal/biz/logic.go", "internal/biz/manual.json", "integration/logic_test.go", ".sf/business-inputs.json"} {
		if fileExists(filepath.Join(dst, name)) {
			t.Fatalf("leaked application file %s", name)
		}
	}
	if !strings.HasPrefix(fixtureContent(t, filepath.Join(dst, "go.mod")), "module example.org/demo") {
		t.Fatal("generated module read the application go.mod")
	}
}

func TestSchemaBusinessNoImplicitOutputSource(t *testing.T) {
	src, dst := businessProject(t, ""), t.TempDir()
	putFixture(t, src, "schema/bindings/app.yaml", "application: Application\n")
	putFixture(t, src, "out/demo/internal/biz/old.go", "package biz\n")
	if err := syncBusinessProject(src, dst); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(dst, "internal/biz/old.go")) {
		t.Fatal("a previous output became a source")
	}
}

func TestSchemaBusinessPaths(t *testing.T) {
	for _, rel := range []string{".", "../outside", "out", "out/demo", "src/../out/demo"} {
		if _, err := LoadConfig(businessProject(t, rel)); err == nil || !strings.Contains(err.Error(), "business_dir") {
			t.Errorf("accepted %s: %v", rel, err)
		}
	}
	src := businessProject(t, "custom/src")
	dst := filepath.Join(src, "elsewhere")
	if err := syncBusinessProject(src, t.TempDir()); err != nil || dirExists(filepath.Join(src, "custom")) {
		t.Fatalf("generation must not require or create business sources: %v", err)
	}
	if err := syncBusinessProject(src, filepath.Join(src, "custom")); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("overlap with future business source: %v", err)
	}
	source := putFixture(t, src, "custom/src/internal/biz/logic.go", "package biz\n")
	for _, dir := range []string{"custom", "custom/src", "custom/src/build"} {
		if err := syncBusinessProject(src, filepath.Join(src, dir)); err == nil || !strings.Contains(err.Error(), "overlap") {
			t.Errorf("overlapping output %s: %v", dir, err)
		}
	}
	t.Run("symlinks", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(src, "custom/src"), filepath.Join(src, "alias")); err != nil {
			t.Skip(err)
		}
		if err := syncBusinessProject(src, filepath.Join(src, "alias/build")); err == nil || !strings.Contains(err.Error(), "overlap") {
			t.Fatalf("accepted aliased output: %v", err)
		}
	})
	if fixtureContent(t, source) != "package biz\n" || dirExists(dst) || dirExists(filepath.Join(src, "custom/src/build")) {
		t.Fatal("invalid input changed the project")
	}
}
