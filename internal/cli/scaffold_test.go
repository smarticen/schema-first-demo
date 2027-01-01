package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args ...string) error {
	cmd := NewRootCommand()
	cmd.SetArgs(args)
	return cmd.Execute()
}

func put(t *testing.T, name, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, name, want string) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || string(got) != want {
		t.Fatalf("%s: got %q, %v, want %q", name, got, err, want)
	}
}

func TestLayoutDistributesLocalTemplates(t *testing.T) {
	base := t.TempDir()
	layout := filepath.Join(base, "team")
	project := filepath.Join(base, "shop")
	put(t, filepath.Join(layout, "README.md.tmpl"), "{{.Name}}")
	put(t, filepath.Join(layout, "templates/languages/custom/apps/worker/build.txt.tmpl"), "{{.Name}} {{.Language}}")
	put(t, filepath.Join(layout, "templates/languages/custom/modules/actor/__name__.txt.tmpl"), "{{.Purpose}} {{.Data.queue}}")
	put(t, filepath.Join(layout, "worker.yaml"), "queue: invoices")
	if err := runCLI("new", project, "-r", layout); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "README.md"), "shop")
	wantFile(t, filepath.Join(project, "templates/languages/custom/apps/worker/build.txt.tmpl"), "{{.Name}} {{.Language}}")
	if err := runCLI("add", "app", "worker", "jobs/billing", "-d", project, "--lang", "custom"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "jobs/billing/build.txt"), "billing custom")
	if err := runCLI("add", "module", "actor", "jobs/billing/inbox", "-d", project, "--lang", "custom", "--purpose", "read", "--data", "worker.yaml"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "jobs/billing/inbox/inbox.txt"), "read invoices")
}

func TestDefaultProjectLayout(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "shop")
	exported := filepath.Join(base, "layout")
	if err := runCLI("new", project); err != nil {
		t.Fatal(err)
	}
	if err := runCLI("template", "export", exported); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{project, exported} {
		if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
			t.Errorf("missing development instructions in %s: %v", root, err)
		}
		for _, name := range []string{"apps", "packages", "libs", "contracts", "deploy", "tools", "tests", "templates"} {
			dir := filepath.Join(root, name)
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				t.Fatalf("missing layout directory %s: %v", dir, err)
			}
		}
		if _, err := os.Stat(filepath.Join(root, "services")); !os.IsNotExist(err) {
			t.Errorf("unexpected services directory in %s: %v", root, err)
		}
	}
}

// A starter is useful only if its tests exercise the code that sf actually wrote.
// Keep this independent of Task, the example projects and the surrounding Go workspace.
func TestGoStarters(t *testing.T) {
	project := t.TempDir()
	for _, app := range []string{"api", "worker"} {
		t.Run(app, func(t *testing.T) {
			dir := "services/" + app
			if err := runCLI("add", "app", app, dir, "--lang", "go", "-d", project); err != nil {
				t.Fatal(err)
			}
			if app == "api" {
				for _, pattern := range []string{"actor", "composition", "effect", "fsm", "pipeline", "transaction"} {
					if err := runCLI("add", "module", pattern, dir+"/internal/"+pattern, "--lang", "go", "-d", project); err != nil {
						t.Fatal(err)
					}
				}
			}
			cmd := exec.Command("go", "test", "-json", "-count=1", "-timeout=30s", "./...")
			cmd.Dir = filepath.Join(project, dir)
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go test: %v\n%s", err, output)
			}
			for line := range bytes.Lines(output) {
				var event struct{ Action, Package, Test string }
				if err := json.Unmarshal(line, &event); err != nil {
					t.Fatal(err)
				}
				if event.Action == "pass" && event.Test != "" && strings.Contains(event.Package, "/cmd/") {
					return
				}
			}
			t.Error("no application entry test passed")
		})
	}
}

func TestComponentsChooseLanguagesIndependently(t *testing.T) {
	project := t.TempDir()
	if err := runCLI("new", project); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(project, "orders.yaml"), "module: company.test/orders")
	if err := runCLI("add", "app", "api", "apps/orders", "-d", project, "--lang", "go", "--data", "orders.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := runCLI("add", "app", "apps/portal", "--template", "web", "-d", project, "--lang", "typescript"); err != nil {
		t.Fatal(err)
	}
	if err := runCLI("add", "app", "worker", "apps/reports", "-d", project, "--lang", "python"); err != nil {
		t.Fatal(err)
	}
	if err := runCLI("add", "lib", "libs/money", "-d", project); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, "libs/money/README.md")); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "apps/orders/go.mod"), "module company.test/orders\n\ngo 1.24.0\n")
	for _, name := range []string{"apps/orders/cmd/server/main.go", "apps/portal/tsconfig.json", "apps/portal/index.html", "apps/reports/main.py"} {
		if _, err := os.Stat(filepath.Join(project, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"go.mod", "tsconfig.json", "apps/orders/tsconfig.json", "apps/portal/go.mod"} {
		if _, err := os.Stat(filepath.Join(project, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected language config %s: %v", name, err)
		}
	}
}

func TestSharedPackagesUseCallerPaths(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "backend/go.mod"), "module company.test/backend\n")
	for _, pkg := range []struct {
		language, dir, name, entry string
	}{
		{"go", "backend/internal/money", "money", "doc.go"},
		{"typescript", "packages/ui", "ui", "src/index.ts"},
		{"python", "analytics/price-rules", "price_rules", "src/price_rules/__init__.py"},
	} {
		if err := runCLI("add", "package", pkg.dir, "-d", project, "--lang", pkg.language, "--name", pkg.name); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(project, pkg.dir, pkg.entry)); err != nil {
			t.Fatal(err)
		}
	}
	wantFile(t, filepath.Join(project, "backend/go.mod"), "module company.test/backend\n")
	if _, err := os.Stat(filepath.Join(project, "backend/internal/money/go.mod")); !os.IsNotExist(err) {
		t.Fatalf("unexpected nested Go module: %v", err)
	}
	put(t, filepath.Join(project, "templates/languages/custom/modules/package/export.tmpl"), "{{.Path}}")
	if err := runCLI("add", "package", "shared/money", "-d", project, "--lang", "custom"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "shared/money/export"), "shared/money")
}

func TestAddMissingPreservesEdits(t *testing.T) {
	project := t.TempDir()
	template := filepath.Join(project, "templates/modules/subscriber")
	put(t, filepath.Join(template, "main.txt.tmpl"), "{{.Data.missing}}")
	put(t, filepath.Join(template, "hooks/__name__.txt.tmpl"), "{{.Name}}")
	put(t, filepath.Join(project, "existing/main.txt"), "edited")
	args := []string{"add", "module", "subscriber", "existing", "-d", project}
	if err := runCLI(args...); err == nil {
		t.Fatal("an existing directory requires --add-missing")
	}
	if err := runCLI(append(args, "--add-missing")...); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "existing/main.txt"), "edited")
	wantFile(t, filepath.Join(project, "existing/hooks/existing.txt"), "existing")
}

func TestLayoutCollisionLeavesOriginalFiles(t *testing.T) {
	project := t.TempDir()
	layout := t.TempDir()
	put(t, filepath.Join(layout, "README.md"), "team")
	put(t, filepath.Join(layout, "components.md"), "new")
	put(t, filepath.Join(project, "components.md"), "original")
	if err := runCLI("new", project, "-r", layout); err == nil {
		t.Fatal("expected a conflicting file")
	}
	wantFile(t, filepath.Join(project, "components.md"), "original")
	if _, err := os.Stat(filepath.Join(project, "README.md")); !os.IsNotExist(err) {
		t.Fatalf("partial project left on disk: %v", err)
	}
}

func TestAppAndModuleCanShareATemplateName(t *testing.T) {
	project := t.TempDir()
	for _, kind := range []string{"app", "module"} {
		put(t, filepath.Join(project, "templates", kind+"s", "embedding", "__name__.txt.tmpl"),
			"{{.Kind}} {{.Pattern}} {{.Path}} {{.Language}} {{.Purpose}}")
	}
	if err := runCLI("add", "app", "embedding", "jobs/encoder", "-d", project, "--lang", "rust", "--purpose", "serve"); err != nil {
		t.Fatal(err)
	}
	if err := runCLI("add", "module", "embedding", "jobs/encoder/client", "-d", project, "--lang", "rust", "--purpose", "call"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "jobs/encoder/encoder.txt"), "app embedding jobs/encoder rust serve")
	wantFile(t, filepath.Join(project, "jobs/encoder/client/client.txt"), "module embedding jobs/encoder/client rust call")
}

func TestTemplateListAndAddAgreeOnLocalOverrides(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, "templates/apps/api/main.txt.tmpl"), "generic")
	put(t, filepath.Join(project, "templates/languages/go/apps/api/main.txt.tmpl"), "go")
	put(t, filepath.Join(project, "templates/modules/api/main.txt.tmpl"), "module")
	for _, tc := range []struct{ language, variant, source, want string }{
		{"go", "go", "templates/languages/go/apps/api", "go"},
		{"typescript", "*", "templates/apps/api", "generic"},
	} {
		cmd := NewRootCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"template", "list", "-d", project, "--kind", "app", "--lang", tc.language})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		rows := out.String()
		if !strings.Contains(rows, "app\tapi\t"+tc.variant+"\t"+tc.source+"\n") ||
			strings.Count(rows, "app\tapi\t") != 1 || strings.Contains(rows, "module\t") {
			t.Fatalf("wrong selection for %s: %s", tc.language, rows)
		}
		dest := "apps/" + tc.language
		if err := runCLI("add", "app", "api", dest, "--lang", tc.language, "-d", project); err != nil {
			t.Fatal(err)
		}
		wantFile(t, filepath.Join(project, dest, "main.txt"), tc.want)
		if _, err := os.Stat(filepath.Join(project, dest, "README.md")); !os.IsNotExist(err) {
			t.Fatalf("local app unexpectedly inherited a built-in file: %v", err)
		}
	}
}

func TestAppTemplateInitAndIncrementalAdd(t *testing.T) {
	project := t.TempDir()
	template := filepath.Join(project, "templates/languages/go/apps/public")
	if err := runCLI("template", "init", template, "--from", "api"); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(template, "owner.tmpl"), "{{.Name}}")
	put(t, filepath.Join(project, "apps/catalog/cmd/server/main.go"), "edited")
	args := []string{"add", "app", "public", "apps/catalog", "-d", project, "--lang", "go"}
	if err := runCLI(args...); err == nil {
		t.Fatal("extending an existing app requires --add-missing")
	}
	if err := runCLI(append(args, "--add-missing")...); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "apps/catalog/owner"), "catalog")
	wantFile(t, filepath.Join(project, "apps/catalog/cmd/server/main.go"), "edited")
	wantFile(t, filepath.Join(project, "apps/catalog/go.mod"), "module example.com/catalog\n\ngo 1.24.0\n")
}

func TestExportPreservesAppTemplatesUntilAdd(t *testing.T) {
	base := t.TempDir()
	layout, project := filepath.Join(base, "layout"), filepath.Join(base, "project")
	if err := runCLI("template", "export", layout); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(layout, "templates/apps/worker/__name__.tmpl"), "{{.Name}}")
	if err := runCLI("new", project, "-r", layout); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "templates/apps/worker/__name__.tmpl"), "{{.Name}}")
	if err := runCLI("add", "app", "worker", "apps/reports", "-d", project); err != nil {
		t.Fatal(err)
	}
	wantFile(t, filepath.Join(project, "apps/reports/reports"), "reports")
}

func TestAppTemplateSelectionIsExplicit(t *testing.T) {
	project := t.TempDir()
	for _, args := range [][]string{
		{"add", "service", "apps/orders"},
		{"add", "app", "apps/api"},
		{"add", "app", "actor", "apps/orders", "--lang", "go"},
		{"add", "module", "api", "apps/orders"},
		{"add", "app", "api", "apps/orders", "--template", "worker"},
		{"add", "app", "api", "templates/apps/orders"},
		{"template", "list", "--kind", "unknown"},
	} {
		if err := runCLI(append(args, "-d", project)...); err == nil {
			t.Errorf("unexpectedly accepted %v", args)
		}
	}
}
