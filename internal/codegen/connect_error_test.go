package codegen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"text/template"

	"schema-first-demo/templates"
)

// Compile the emitted adapter against the dependencies of a fullstack app.
func TestConnectErrorMetadata(t *testing.T) {
	src, err := RenderTemplate("", "go/connect.go.tmpl", &ProjectModel{Services: []*ServiceModel{{
		Slug: "book", FullName: "book.v1.BookService",
		Methods: []*MethodModel{{ProtoName: "Get", GoName: "Get"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/connect/error_test.go")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, raw := range map[string][]byte{"go.mod": testModule(t, "example.org/app", "fullstack", "none"), "connect.go": src, "error_test.go": fixture} {
		if err := os.WriteFile(filepath.Join(root, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-mod=mod", "-count=1", ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Connect error handling: %v\n%s", err, out)
	}
}

func testModule(t *testing.T, module, target, db string) []byte {
	t.Helper()
	mod, err := template.ParseFS(templates.FS, "kratos-layout/go.mod.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	if err := mod.Execute(&body, map[string]string{"GoModule": module, "Target": target, "DB": db}); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}
