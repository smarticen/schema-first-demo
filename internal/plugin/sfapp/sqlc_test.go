package sfapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestSQLCLayout(t *testing.T) {
	for _, mode := range []string{"default", "bound", "declarations"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			cfg := Config{GoModule: "example.org/notes", Name: "notes", DB: "sqlite", Source: t.TempDir(), Target: "go"}
			write := func(dir, name, body string) {
				t.Helper()
				if err := writeFile(dir, name, []byte(body)); err != nil {
					t.Fatal(err)
				}
			}
			read := func(name string) string {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(root, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			const ddl = "CREATE TABLE notes (id integer PRIMARY KEY);"
			write(root, sqlRoot+"/snapshot/schema.sql", ddl)
			query := "-- name: ListNotes :many\nSELECT id FROM notes;"
			binding := &codegen.Bindings{SQLC: mode != "default"}
			base := "schema/sql"
			if mode == "declarations" {
				base += "/sqlite"
				write(cfg.Source, base+"/sqlc_schema.sql", "CREATE TABLE hints (id integer PRIMARY KEY);")
				query += "\n-- name: ListHints :many\nSELECT id FROM hints;"
			}
			write(cfg.Source, base+"/migrations/001.sql", ddl)
			write(cfg.Source, base+"/queries/notes.sql", query)
			if err := cfg.stageSource(root); err != nil {
				t.Fatal(err)
			}
			inputs, err := StageSQLC(cfg.Source, cfg.DB, root, binding)
			if err != nil {
				t.Fatal(err)
			}
			if err := renderGoLayout(root, cfg, nil, inputs); err != nil {
				t.Fatal(err)
			}
			if err := inputs.CheckOutputs(root); err != nil {
				t.Fatal(err)
			}
			if err := runGoTool(filepath.Join(root, sqlRoot), "sqlc", "generate"); err != nil {
				t.Fatal(err)
			}
			if read(sqlRoot+"/snapshot/schema.sql") != ddl {
				t.Fatal("sqlc declarations changed runtime schema")
			}
			out, typ := "internal/data/db", "*db.Queries"
			if binding.SQLC {
				out, typ = "internal/queries", "db.Querier"
			}
			for _, name := range []string{"data.go", "data_test.go"} {
				if !strings.Contains(read("internal/data/"+name), cfg.GoModule+"/"+out) {
					t.Fatal(name + " imports wrong package")
				}
			}
			if !strings.Contains(read("internal/data/data.go"), "Q(ctx context.Context) "+typ) || !strings.Contains(read(out+"/querier.go"), "ListNotes(") || strings.Contains(read(out+"/notes.sql.go"), "const ListNotes =") != binding.SQLC {
				t.Fatal("unexpected generated query contract")
			}
			if binding.SQLC && inputs.CheckOutputs(root) == nil {
				t.Fatal("allowed overwriting primary sqlc package")
			}
			if mode == "declarations" && !strings.Contains(read(out+"/querier.go"), "ListHints(") {
				t.Fatal("missing sqlc declaration")
			}
		})
	}
}

func TestServerSQLSources(t *testing.T) {
	for _, db := range []string{"postgres", "mysql"} {
		t.Run(db, func(t *testing.T) {
			cfg := Config{DB: db, Source: t.TempDir(), GoModule: "example.org/notes", Name: "notes", Target: "go"}
			base := "schema/sql/" + db
			write := func(file, body string) {
				t.Helper()
				if err := writeFile(cfg.Source, base+"/"+file, []byte(body)); err != nil {
					t.Fatal(err)
				}
			}
			write("queries/find.sql", "-- name: Find :one\nSELECT id FROM notes WHERE id = 1;")
			root := t.TempDir()
			if err := cfg.stageSource(root); err != nil {
				t.Fatal(err)
			}
			if cfg.sourceHistory {
				t.Fatal("query-only source suppressed generated CRUD migrations")
			}
			if _, err := os.Stat(filepath.Join(root, sqlRoot, "queries/find.sql")); err != nil {
				t.Fatal(err)
			}
			if err := renderGoLayout(root, cfg, nil, SQLCLayout{}); err != nil {
				t.Fatal(err)
			}
			const ddl = "CREATE TABLE notes (id bigint PRIMARY KEY);"
			if err := writeFile(root, sqlRoot+"/snapshot/schema.sql", []byte(ddl)); err != nil {
				t.Fatal(err)
			}
			if err := runGoTool(filepath.Join(root, sqlRoot), "sqlc", "generate"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "internal/data/db/find.sql.go")); err != nil {
				t.Fatal(err)
			}
			write("migrations/001_notes.sql", ddl)
			root = t.TempDir()
			if err := cfg.stageSource(root); err != nil {
				t.Fatal(err)
			}
			if !cfg.sourceHistory {
				t.Fatal("ignored application history")
			}
			if err := renderProjectMigrations(root, cfg, nil); err == nil || !strings.Contains(err.Error(), "missing atlas.sum") {
				t.Fatalf("unchecked history: %v", err)
			}
		})
	}
}

func TestSQLCAlternative(t *testing.T) {
	cfg := Config{Source: t.TempDir(), DB: "sqlite", Target: "go", Name: "notes", GoModule: "example.org/notes"}
	root := t.TempDir()
	write := func(dir, name, body string) {
		t.Helper()
		if err := writeFile(dir, name, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	const ddl = "CREATE TABLE notes (id INTEGER PRIMARY KEY);"
	write(root, sqlRoot+"/snapshot/schema.sql", ddl)
	write(root, sqlRoot+"/queries/notes.sql", "-- name: Find :one\nSELECT id FROM notes WHERE id=?;")
	write(cfg.Source, "schema/sql/sqlite/migrations/001.sql", ddl)
	write(cfg.Source, "schema/sql/queries/shared.sql", "-- name: CountNotes :one\nSELECT count(*) FROM notes;")
	write(cfg.Source, "schema/sql/postgres/migrations/001.sql", ddl)
	write(cfg.Source, "schema/sql/postgres/queries/notes.sql", "-- name: Find :one\nSELECT id FROM notes WHERE id=sqlc.arg(id);")
	for _, dialect := range []string{"sqlite", "postgres"} {
		if err := runGoTool(filepath.Join(cfg.Source, "schema/sql", dialect), "atlas", "migrate", "hash", "--dir", "file://migrations"); err != nil {
			t.Fatal(err)
		}
	}
	layout, err := StageSQLC(cfg.Source, cfg.DB, root, &codegen.Bindings{SQLC: true, SQLCAlternative: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	if err := renderGoLayout(root, cfg, nil, layout); err != nil {
		t.Fatal(err)
	}
	if err := layout.CheckOutputs(root); err != nil {
		t.Fatal(err)
	}
	generate := func() {
		t.Helper()
		if err := runGoTool(filepath.Join(root, sqlRoot), "sqlc", "generate"); err != nil {
			t.Fatal(err)
		}
	}
	generate()
	if err := layout.BindDialect(root); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"internal/queries/postgres_gen.go": "WHERE id=$1", "internal/data/data.go": "db.NewPostgres(tx)", "configs/config.yaml": "${DATABASE_DRIVER:sqlite}", "go.mod": "github.com/jackc/pgx/v5"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !strings.Contains(string(b), want) {
			t.Fatalf("%s: missing %s (%v)", name, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "internal/queries/shared.sql.go")); err != nil {
		t.Fatal(err)
	}
	if err := layout.CheckOutputs(root); err == nil {
		t.Fatal("existing queries allowed")
	}
	for _, s := range []string{"-- name: Other :one\nSELECT id FROM notes WHERE id=$1;", "-- name: Find :one\nSELECT id FROM notes;", "-- name: Find :one\nSELECT id,id FROM notes WHERE id=$1;", "-- name: Find :many\nSELECT id FROM notes WHERE id=$1;"} {
		if err := os.WriteFile(filepath.Join(root, sqlRoot, "postgres/queries/notes.sql"), []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
		generate()
		if err := layout.BindDialect(root); err == nil || (!strings.Contains(err.Error(), "incompatible") && !strings.Contains(err.Error(), "missing postgres")) {
			t.Fatalf("expected signature mismatch for %s: %v", s, err)
		}
	}
	write(root, sqlRoot+"/postgres/queries/shared.sql", "-- collision")
	if err := layout.CheckOutputs(root); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("shared filename collision: %v", err)
	}
}
