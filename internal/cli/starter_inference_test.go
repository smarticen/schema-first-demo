package cli

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestStarterColumnOptions(t *testing.T) {
	fields, err := parseResourceFields("name:string,price:uint64")
	if err != nil {
		t.Fatal(err)
	}
	name, price := fields[0].Column, fields[1].Column
	name.ColumnName, name.Unique, name.Index = "display_name", true, true
	price.ColumnName, price.Index = "cost_units", true
	spec := resourceSpec{Table: "items", Fields: fields, Starter: true}
	ddl, err := spec.InitialSQLiteMigration("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(ddl), "UNIQUE") != 1 || strings.Count(string(ddl), "CREATE INDEX") != 1 {
		t.Fatalf("redundant constraints:\n%s", ddl)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, &spec); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP INDEX idx_items_column_cost_units"); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, &spec); err == nil {
		t.Fatal("missing required index")
	}
	if _, err := db.Exec("CREATE UNIQUE INDEX composite ON items(cost_units, display_name)"); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, &spec); err != nil {
		t.Fatalf("composite lookup index: %v", err)
	}
	price.Unique = true
	if err := checkStarterStorage(db, &spec); err == nil {
		t.Fatal("composite index accepted as a single-column UNIQUE constraint")
	}
	price.ColumnName = name.ColumnName
	if _, err := spec.InitialSQLiteMigration(""); err == nil {
		t.Fatal("duplicate physical column")
	}
	price.ColumnName, price.SQLType = "cost_units", "TEXT"
	if _, err := spec.InitialSQLiteMigration(""); err == nil {
		t.Fatal("custom storage type without explicit SQL")
	}
}

func TestInferStarterStorage(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil || findAtlasBin() == "" {
		t.Skip("requires Buf and Atlas")
	}
	// Leave go_package out, as in a portable model authored for both backends.
	spec, err := makeResourceSpec(&ProjectConfig{Target: targetTypeScript}, "line_item", "name:string,price:uint64,updated:timestamp,available:bool", true)
	if err != nil {
		t.Fatal(err)
	}
	spec.Starter = true
	contract, err := codegen.RenderTemplate("", "proto/resource.proto.tmpl", spec)
	if err != nil {
		t.Fatal(err)
	}
	model := t.TempDir()
	source := strings.NewReplacer(
		"name = 2 [(sf.arch.v2.field_contract) = {", `name = 2 [(sf.arch.v2.field_contract) = { column: "display_name", unique: true,`,
		"price = 3 [(sf.arch.v2.field_contract) = {", `price = 3 [(sf.arch.v2.field_contract) = { column: "cost_units", index: true,`,
	).Replace(string(contract))
	putFixture(t, model, "proto/api/line_item/v1/line_item.proto", source)
	base := ProjectConfig{Name: "orders", GoModule: "example.org/orders", Target: targetGo, DB: dbNone, inferredNoDB: true}
	applyConfigDefaults(&base)
	if err := prepareAPIWorkspace(model, base.GoModule); err != nil {
		t.Fatal(err)
	}
	fds, err := buildAPIDescriptors(model, buildToolEnv())
	if err != nil {
		t.Fatal(err)
	}
	include := apiInputs(model)
	infer := func(dir string, cfg *ProjectConfig) error {
		return inferStarterStorage(dir, cfg, fds, include, nil)
	}
	spec.Fields[0].Column.ColumnName, spec.Fields[0].Column.Unique = "display_name", true
	spec.Fields[1].Column.ColumnName, spec.Fields[1].Column.Index = "cost_units", true
	expected, err := spec.InitialSQLiteMigration("")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{targetGo, targetFullStack} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			cfg := base
			cfg.Target = target
			if err := infer(root, &cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.DB != "sqlite" || cfg.inferredNoDB {
				t.Fatal("did not resolve SQLite from the CRUD contract")
			}
			dir := migrationDir(root)
			first := filepath.Join(dir, "001_create_line_items.sql")
			sum := filepath.Join(dir, "atlas.sum")
			if got := fixtureContent(t, first); got != string(expected) {
				t.Fatalf("initial migration diverged from field contracts:\n%s", got)
			}
			if _, _, err := inspectHistory(dir, &cfg, &spec); err != nil {
				t.Fatal(err)
			}
			// A reviewed edit must survive all subsequent generations.
			reviewed := string(expected) + "\n-- local customization\n"
			writeDraftFixture(t, first, reviewed)
			if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
				t.Fatal(err)
			}
			digest := fixtureContent(t, sum)
			cfg = base
			if err := infer(root, &cfg); err != nil || cfg.DB != "sqlite" || fixtureContent(t, first) != reviewed || fixtureContent(t, sum) != digest {
				t.Fatalf("did not preserve reviewed migration: %v", err)
			}
			writeDraftFixture(t, first, reviewed+"-- unreviewed\n")
			cfg = base
			if err := infer(root, &cfg); err == nil || fixtureContent(t, sum) != digest {
				t.Fatal("silently repaired checksum mismatch")
			}
			if err := os.Remove(sum); err != nil {
				t.Fatal(err)
			}
			if err := infer(root, &cfg); err == nil || fileExists(sum) {
				t.Fatal("recreated a missing checksum")
			}
			if err := os.RemoveAll(filepath.Dir(dir)); err != nil {
				t.Fatal(err)
			}
			putFixture(t, root, "sf.yaml", "db: sqlite\n")
			if err := infer(root, &cfg); err == nil || !strings.Contains(err.Error(), "no SQL migrations") || dirExists(dir) {
				t.Fatalf("recreated a missing migration directory: %v", err)
			}
		})
	}
	for _, cfg := range []ProjectConfig{
		{Target: targetTypeScript, DB: dbNone, inferredNoDB: true},
		{Target: targetGo, DB: dbNone},
		{Target: targetGo, DB: "sqlite"},
		{Target: targetFullStack, DB: "postgres"},
	} {
		root, db := t.TempDir(), cfg.DB
		if err := infer(root, &cfg); err != nil || cfg.DB != db || dirExists(migrationDir(root)) {
			t.Errorf("changed explicit storage or Node layout %+v: %v", cfg, err)
		}
	}
	if err := inferStarterStorage(t.TempDir(), &base, fds, func(string) bool { return false }, nil); err != nil || base.DB != dbNone {
		t.Errorf("import-only service activated a starter: %v", err)
	}
	if dirExists(filepath.Join(model, "schema")) || dirExists(filepath.Join(model, "internal")) {
		t.Error("model directory acquired generated SQL")
	}
}
