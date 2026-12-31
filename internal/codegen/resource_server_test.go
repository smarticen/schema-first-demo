package codegen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Include an optional cycle, a unique self-link and a composite link whose
// physical column names differ from its declared field names and order.
func serverSchemaExample(t *testing.T) []*ResourceSpec {
	t.Helper()
	field := func(name, kind string) ResourceField {
		f, ok := NewResourceField(name, kind)
		if !ok {
			t.Fatalf("missing field type %s", kind)
		}
		return f
	}
	link := func(name, column, typ string, required, unique bool) ResourceField {
		f := field(name, "string")
		f.Column.ColumnName, f.Column.Unique = column, unique
		f.Reference = &ResourceReference{Type: typ}
		f.Required = required
		return f
	}
	const person, entry = "directory.example.org/Person", "directory.example.org/Entry"
	label := field("label", "string")
	label.Column.ColumnName, label.Column.Unique = "group", true
	resources := []*ResourceSpec{
		{Table: "people", ResourceType: person, Name: "person", SoftDelete: true, Fields: []ResourceField{
			link("manager_id", "manager", person, false, true),
			link("pinned_id", "pinned", entry, false, false),
			label,
		}},
		{Table: "entries", ResourceType: entry, Name: "entry", SoftDelete: true, UniqueTogether: []string{"editor", "author"}, Fields: []ResourceField{
			link("owner_id", "author", person, true, false),
			link("reviewer_id", "editor", person, true, false),
			link("approver_id", "approver", person, false, true),
			field("title", "string"), field("done", "bool"), field("calls", "int32"), field("views", "uint32"),
			field("rate", "float"), field("weight", "double"), field("balance", "int64"), field("credits", "uint64"), field("when_due", "timestamp"),
		}},
	}
	if err := ResolveReferences(resources); err != nil {
		t.Fatal(err)
	}
	return resources
}

func TestServerSchema(t *testing.T) {
	for _, dialect := range []string{"postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			resources := serverSchemaExample(t)
			render := func() []byte {
				t.Helper()
				ddl, err := ServerSchema(dialect, "", resources)
				if err != nil {
					t.Fatal(err)
				}
				return ddl
			}
			ddl := render()
			slices.Reverse(resources)
			if !bytes.Equal(ddl, render()) {
				t.Fatal("declaration order changed the desired schema")
			}
			q := func(name string) string { return sqlIdentifier(dialect, name) }
			sql := string(ddl)
			for _, part := range []string{
				q("group"), q("sf_required__entries__author"),
				q("author") + " VARCHAR(36) NOT NULL DEFAULT ''",
				"CASE WHEN status = 1 THEN NULLIF(" + q("editor") + ", '') END",
				"CASE WHEN status = 1 AND " + q("manager") + " <> id THEN NULLIF(",
				"UNIQUE (id, status)",
				"FOREIGN KEY (" + q("sf_active__author") + ", status) REFERENCES " + q("people") + " (id, status)",
				"FOREIGN KEY (" + q("sf_external__manager") + ", status)",
				"UNIQUE INDEX " + q("sf_unique__entries__together") + " ON " + q("entries") + " (" + q("sf_active__editor") + ", " + q("sf_active__author") + ")",
				"UNIQUE INDEX " + q("sf_unique__people__ref__manager"),
				q("views") + " BIGINT", q("credits") + " BIGINT", q("done") + " BOOLEAN",
			} {
				if !strings.Contains(sql, part) {
					t.Fatalf("missing %s:\n%s", part, sql)
				}
			}
			if strings.Count(sql, "FOREIGN KEY") != 5 || strings.Index(sql, "ALTER TABLE") < strings.LastIndex(sql, "CREATE TABLE") {
				t.Fatalf("cyclic references cannot be installed:\n%s", sql)
			}
			if dialect == "mysql" && (!strings.Contains(sql, "utf8mb4_0900_bin") || !strings.Contains(sql, q("group")+" VARCHAR(768)")) {
				t.Fatal("indexed strings must preserve byte-wise comparison within MySQL key limits")
			}
		})
	}
}

func TestServerSchemaRejectsInvalidBindings(t *testing.T) {
	for name, breakModel := range map[string]func([]*ResourceSpec){
		"duplicate table":     func(rs []*ResourceSpec) { rs[1].Table = rs[0].Table },
		"invalid table":       func(rs []*ResourceSpec) { rs[1].Table = "table with spaces" },
		"duplicate column":    func(rs []*ResourceSpec) { rs[1].Fields[1].Column.ColumnName = "author" },
		"reserved column":     func(rs []*ResourceSpec) { rs[1].Fields[1].Column.ColumnName = "id" },
		"overlong column":     func(rs []*ResourceSpec) { rs[0].Fields[0].Column.ColumnName = strings.Repeat("x", 65) },
		"missing target":      func(rs []*ResourceSpec) { rs[0].Fields[0].Reference.Table = "missing" },
		"nullable composite":  func(rs []*ResourceSpec) { rs[1].UniqueTogether = []string{"approver", "author"} },
		"duplicate composite": func(rs []*ResourceSpec) { rs[1].UniqueTogether = []string{"author", "author"} },
		"custom sql":          func(rs []*ResourceSpec) { rs[1].Fields[0].Column.SQLType = "longtext" },
		"missing status":      func(rs []*ResourceSpec) { rs[0].SoftDelete = false },
	} {
		t.Run(name, func(t *testing.T) {
			rs := serverSchemaExample(t)
			breakModel(rs)
			for _, dialect := range []string{"mysql", "postgres"} {
				if sql, err := ServerSchema(dialect, "", rs); err == nil || len(sql) != 0 {
					t.Fatalf("invalid %s schema accepted: %s", dialect, sql)
				}
			}
		})
	}
}

func TestServerSchemaNamesAndOverride(t *testing.T) {
	s := serverSchema{Dialect: "postgres"}
	long := strings.Repeat("a", 60)
	a, b := s.object("ref", long, "left"), s.object("ref", long, "right")
	if a == b || len(a) > 65 || len(b) > 65 || !strings.HasPrefix(a, `"sf_ref_`) {
		t.Fatalf("bad constraint names: %s %s", a, b)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sql"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sql/resource_server.sql.tmpl"), []byte("{{.Dialect}} {{len .Tables}}"), 0600); err != nil {
		t.Fatal(err)
	}
	sql, err := ServerSchema("mysql", dir, serverSchemaExample(t))
	if err != nil || string(sql) != "mysql 2" {
		t.Fatalf("unexpected override result %s: %v", sql, err)
	}
}

// Run with SF_TEST_SERVER_SCHEMA=1. Atlas creates and removes its own clean
// Docker databases. No application DSN or existing migrations are consulted.
func TestServerSchemaAtlas(t *testing.T) {
	if testing.Short() || os.Getenv("SF_TEST_SERVER_SCHEMA") != "1" {
		t.Skip("set SF_TEST_SERVER_SCHEMA=1 to exercise Atlas, Docker and sqlc")
	}
	for _, c := range []struct{ dialect, engine, dev string }{
		{"postgres", "postgresql", "docker://postgres/17/dev?search_path=public"},
		{"mysql", "mysql", "docker://mysql/8.4/dev"},
	} {
		t.Run(c.dialect, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name string, data []byte) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			run := func(bin string, args ...string) {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), bin, args...)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", bin, err, out)
				}
			}
			ddl, err := ServerSchema(c.dialect, "", serverSchemaExample(t))
			if err != nil {
				t.Fatal(err)
			}
			write("desired.sql", ddl)
			for _, name := range []string{"initial", "replay"} {
				run("atlas", "migrate", "diff", name, "--dir", "file://migrations", "--to", "file://desired.sql", "--dev-url", c.dev)
			}
			files, err := filepath.Glob(filepath.Join(dir, "migrations", "*.sql"))
			if err != nil || len(files) != 1 {
				t.Fatalf("expected an idempotent Atlas diff, got %v: %v", files, err)
			}
			write("queries.sql", []byte("-- name: ListEntries :many\nSELECT id, author, editor FROM entries WHERE status = 1;\n"))
			write("sqlc.yaml", []byte("version: '2'\nsql:\n  - engine: "+c.engine+"\n    schema: migrations\n    queries: queries.sql\n    gen:\n      go:\n        out: store\n"))
			run("sqlc", "generate")

			// Replay Atlas's actual SQL. These steps also verify that optional
			// blank keys can repeat and a self-link doesn't block its own deletion.
			migration, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			lifecycle := string(migration) + `
INSERT INTO people(id, created_at, updated_at, ` + sqlIdentifier(c.dialect, "group") + `)
VALUES ('a','','','A'), ('b','','','a'), ('c','','','A ');
UPDATE people SET manager='c' WHERE id='c';
UPDATE people SET status=2 WHERE id='c';
INSERT INTO entries(id, created_at, updated_at, author, editor) VALUES ('x','','','a','b');
UPDATE entries SET status=2 WHERE id='x';
INSERT INTO entries(id, created_at, updated_at, author, editor) VALUES ('y','','','a','b');
`
			for _, rejection := range []struct{ constraint, statement string }{
				{"sf_ref__entries__editor", "UPDATE people SET status=2 WHERE id='b';"},
				{"sf_unique__entries__together", "UPDATE entries SET status=1 WHERE id='x';"},
				{"sf_ref__entries__author", "UPDATE entries SET author='c' WHERE id='y';"},
			} {
				write("rejected.sql", []byte(lifecycle+rejection.statement))
				check := exec.CommandContext(t.Context(), "atlas", "schema", "inspect", "--url", "file://rejected.sql", "--dev-url", c.dev)
				check.Dir = dir
				if out, err := check.CombinedOutput(); err == nil || !strings.Contains(string(out), rejection.constraint) {
					t.Fatalf("expected %s to reject %s: %v\n%s", rejection.constraint, rejection.statement, err, out)
				}
			}
		})
	}
}
