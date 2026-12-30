package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the emitted list query with its real AIP builder. Both the context
// predicate and the request scope are optional on each invocation.
func TestPostgresListScopeBindings(t *testing.T) {
	project := &ProjectModel{GoModule: "example.org/catalog", DB: "postgres", Bindings: &Bindings{
		Scopes:  map[string]string{"Book": "VisibleBooks"},
		Queries: map[string]string{"VisibleBooks": "reader_id = $1 AND flags ? 'visible'"},
	}}
	service := &ServiceModel{
		Resource: "Book", ResourcePlural: "Books", TableName: "books",
		HasSoftDelete: true, ScopeField: "tenant_id", ResourceMsg: &MessageModel{},
	}
	repo, err := RenderTemplate("", "data.go.tmpl", serviceRenderCtx{project, service, project.DB})
	if err != nil {
		t.Fatal(err)
	}
	builder, err := RenderTemplate("", "aip_sql.go.tmpl", project)
	if err != nil {
		t.Fatal(err)
	}
	// Stop before the database call so this test also runs without a server.
	list := string(repo)
	start := strings.Index(list, "var baseWhere")
	end := strings.Index(list, "rows, err := r.data.QueryContext")
	if start < 0 || end <= start {
		t.Fatal("missing generated list query")
	}
	fixture, err := os.ReadFile("testdata/bindings/list_test.go")
	if err != nil {
		t.Fatal(err)
	}
	test := strings.Replace(string(fixture), "// generated query", list[start:end], 1)
	root := t.TempDir()
	aip, check := filepath.Join(root, "aip.go"), filepath.Join(root, "list_test.go")
	for path, contents := range map[string][]byte{aip: builder, check: []byte(test)} {
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-p", "1", "-mod=readonly", "-count=1", aip, check)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated PostgreSQL list query: %v\n%s", err, out)
	}
}
