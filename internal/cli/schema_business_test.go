package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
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

func TestDeclaredTemplateInputs(t *testing.T) {
	src, out := businessProject(t, ""), t.TempDir()
	putFixture(t, src, "sf.yaml", `name: demo
go_module: example.org/demo
db: none
codegen:
  template_dir: rules
  custom:
    - template_dir: schema/custom_templates/docs
      out: docs
      data: schema/labels.yaml
    - preset: mcp
      out: tools
`)
	const override = "rules/go/mcp_tools.go.tmpl"
	const contract = "rules/proto/resource.proto.tmpl"
	const extra = "schema/custom_templates/docs/index.md.tmpl"
	const undeclared = "schema/custom_templates/unused/secret.md.tmpl"
	putFixture(t, src, contract, "chosen")
	putFixture(t, src, "schema/templates/proto/resource.proto.tmpl", "other")
	putFixture(t, src, override, "package tools\nconst Source = 1")
	putFixture(t, src, extra, "v1 {{.Data.title}}")
	putFixture(t, src, undeclared, "private")
	putFixture(t, src, "schema/labels.yaml", "title: Catalog")
	putFixture(t, src, "rules/notes.txt", "private")
	if err := syncBusinessProject(src, out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{undeclared, "rules/notes.txt", "schema/templates/proto/resource.proto.tmpl"} {
		if fileExists(filepath.Join(out, name)) {
			t.Fatalf("staged %s", name)
		}
	}
	cfg, err := LoadConfig(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := new(codegen.ProjectModel).RenderCustom(out, modelTemplateDir(out, cfg), cfg.Codegen.Custom); err != nil {
		t.Fatal(err)
	}
	if fixtureContent(t, filepath.Join(out, "docs/index.md")) != "v1 Catalog" || !strings.Contains(fixtureContent(t, filepath.Join(out, "tools/mcp_tools_gen.go")), "Source = 1") {
		t.Fatal("project did not render its declared inputs")
	}
	putFixture(t, out, "rules/unrelated.txt", "local")
	putFixture(t, src, extra, "v2")
	if err := os.Remove(filepath.Join(src, override)); err != nil {
		t.Fatal(err)
	}
	if err := syncBusinessProject(src, out); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(out, override)) || fixtureContent(t, filepath.Join(out, extra)) != "v2" || fixtureContent(t, filepath.Join(out, "rules/unrelated.txt")) != "local" {
		t.Fatal("incorrect template refresh")
	}
	putFixture(t, out, extra, "edited")
	if err := os.Remove(filepath.Join(src, extra)); err != nil {
		t.Fatal(err)
	}
	if err := syncBusinessProject(src, out); err == nil || !strings.Contains(err.Error(), "local edits") || fixtureContent(t, filepath.Join(out, extra)) != "edited" {
		t.Fatalf("unprotected local template edits: %v", err)
	}
}

func TestPlanContractTemplateInputs(t *testing.T) {
	for _, dir := range []string{".sf/templates", "rules"} {
		src, work := t.TempDir(), t.TempDir()
		config := "name: project\ntarget: typescript\n"
		if dir != ".sf/templates" {
			config += "codegen:\n  template_dir: " + dir + "\n"
		}
		putFixture(t, src, "sf.yaml", config)
		putFixture(t, src, "proto/model/shop/v1/shop.proto", "syntax = \"proto3\";")
		putFixture(t, src, dir+"/proto/resource.proto.tmpl", "project")
		putFixture(t, src, dir+"/proto/buf.gen.model.yaml.tmpl", "local command")
		putFixture(t, src, "schema/templates/proto/resource.proto.tmpl", "other")
		cfg, err := LoadConfig(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := stagePlanInputs(src, work, cfg); err != nil {
			t.Fatal(err)
		}
		if fixtureContent(t, filepath.Join(work, dir, "proto/resource.proto.tmpl")) != "project" || fileExists(filepath.Join(work, dir, "proto/buf.gen.model.yaml.tmpl")) {
			t.Fatal("plan selected the wrong contract or plugin")
		}
	}
	for _, dir := range []string{"..", ".", "rules/../outside", "/tmp/templates", "rules,extra=opt"} {
		root := t.TempDir()
		putFixture(t, root, "sf.yaml", "name: project\ntarget: typescript\ncodegen:\n  template_dir: "+dir+"\n")
		if _, err := LoadConfig(root); err == nil || !strings.Contains(err.Error(), "template_dir") {
			t.Fatalf("accepted %q: %v", dir, err)
		}
	}
}

func TestMatchingLocalTemplateRemainsUnowned(t *testing.T) {
	src, out := t.TempDir(), t.TempDir()
	cfg := CodegenConfig{TemplateDir: "rules"}
	const name = "rules/go/biz.go.tmpl"
	input := putFixture(t, src, name, "same")
	local := putFixture(t, out, name, "same")
	if err := syncTemplateInputs(src, out, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(input); err != nil {
		t.Fatal(err)
	}
	if err := syncTemplateInputs(src, out, cfg); err != nil {
		t.Fatal(err)
	}
	if fixtureContent(t, local) != "same" {
		t.Fatal("adopted an unowned file")
	}
}

func TestProjectTemplateExport(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	putFixture(t, root, "sf.yaml", "name: project\ntarget: typescript\ncodegen:\n  template_dir: rules\n")
	for _, args := range [][]string{{"export"}, {"export", "alternate"}} {
		cmd := newTemplateCmd()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	if !fileExists("rules/go/biz.go.tmpl") || !fileExists("alternate/go/biz.go.tmpl") || dirExists(".sf/templates") {
		t.Fatal("template export ignored the project directory or an explicit destination")
	}
}
