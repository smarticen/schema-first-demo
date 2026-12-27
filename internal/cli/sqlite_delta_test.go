package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func modelDeltaFixture(t *testing.T) (string, *ProjectConfig, []*resourceSpec) {
	t.Helper()
	if findAtlasBin() == "" {
		t.Skip("requires Atlas")
	}
	root := t.TempDir()
	putFixture(t, root, "go.mod", "module example.com/directory")
	putFixture(t, root, "proto/model/directory/v1/directory.proto", "// compact model")
	cfg := &ProjectConfig{DB: "sqlite", Name: "directory"}
	rs := referenceModel(t)
	rs[0].ResourceType = "directory.example.org/Entry"
	slug, _ := codegen.NewResourceField("slug", "string")
	slug.Column.Unique = true
	rs[1].Fields = append(rs[1].Fields, slug)
	if err := publishInitialMigration(root, migrationDir(root), "", rs[1:]); err != nil {
		t.Fatal(err)
	}
	return root, cfg, rs
}

func TestSQLiteDeltaPreservesRowsAndRelationships(t *testing.T) {
	root, cfg, rs := modelDeltaFixture(t)
	dir := migrationDir(root)
	sum := filepath.Join(dir, "atlas.sum")
	first := filepath.Join(dir, "001_create_people.sql")
	second := filepath.Join(dir, "002_add_resources.sql")
	original, hash := fixtureContent(t, first), fixtureContent(t, sum)
	path := filepath.Join(root, "test.db")
	url := "sqlite://" + filepath.ToSlash(path)
	if err := applyHistory(root, dir, url, ""); err != nil {
		t.Fatal(err)
	}
	db := referenceDB(t, path, nil)
	if _, err := db.Exec("INSERT INTO people(id,slug,created_at,updated_at) VALUES('p','first','',''),('q','second','','')"); err != nil {
		t.Fatal(err)
	}

	// A new table and an optional reverse link arrive in the same revision.
	name, _ := codegen.NewResourceField("name", "string")
	name.Column.ColumnName, name.Column.Index = "display_name", true
	pin, _ := codegen.NewResourceField("pinned_id", "string")
	pin.Column.ColumnName, pin.Column.Unique = "highlight", true
	pin.Reference = &codegen.ResourceReference{Type: rs[0].ResourceType}
	rs[1].Fields = append([]resourceField{name, pin}, rs[1].Fields...)
	if err := codegen.ResolveReferences(rs); err != nil {
		t.Fatal(err)
	}
	if _, _, err := inspectResourceHistory(root, cfg, rs, false); err != nil {
		t.Fatal(err)
	}
	if fileExists(second) || fixtureContent(t, sum) != hash {
		t.Fatal("read-only inspection changed history")
	}
	if _, _, err := inspectResourceHistory(root, cfg, rs, true); err != nil {
		t.Fatal(err)
	}
	delta := fixtureContent(t, second)
	if fixtureContent(t, first) != original || unsafeAtlasDDL.MatchString(delta) || !strings.Contains(delta, `ALTER TABLE "people" ADD COLUMN "display_name"`) {
		t.Fatalf("unexpected migration:\n%s", delta)
	}
	if err := applyHistory(root, dir, url, ""); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM people WHERE display_name='' AND highlight=''").Scan(&count); err != nil || count != 2 {
		t.Fatalf("existing records lost: %d %v", count, err)
	}
	if _, err := db.Exec("UPDATE people SET slug='first' WHERE id='q'"); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatal("existing inline UNIQUE was lost", err)
	}
	if _, err := db.Exec("UPDATE people SET highlight='missing' WHERE id='q'"); err == nil || !strings.Contains(err.Error(), "sf_reference_missing") {
		t.Fatal("dangling link accepted", err)
	}
	if _, err := db.Exec("INSERT INTO entries(id,owner,created_at,updated_at) VALUES('e','p','',''); UPDATE people SET highlight='e' WHERE id='q'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE people SET highlight='e' WHERE id='p'"); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatal("duplicate one-to-one link accepted", err)
	}
	if _, err := db.Exec("UPDATE entries SET status=2 WHERE id='e'"); err == nil || !strings.Contains(err.Error(), "sf_reference_in_use") {
		t.Fatal("linked parent deactivated", err)
	}
	// Extend the already migrated table. Earlier field order differs from
	// the model after SQLite appends columns at the end of the table.
	credit, _ := codegen.NewResourceField("credit", "uint64")
	rs[1].Fields = append(rs[1].Fields, credit)
	if _, _, err := inspectResourceHistory(root, cfg, rs, true); err != nil {
		t.Fatal(err)
	}
	if err := applyHistory(root, dir, url, ""); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, rs[1]); err != nil {
		t.Fatal(err)
	}
	hash = fixtureContent(t, sum)
	if _, _, err := inspectResourceHistory(root, cfg, rs, true); err != nil || fixtureContent(t, sum) != hash || fixtureContent(t, second) != delta {
		t.Fatalf("regeneration is not idempotent: %v", err)
	}
	// A manually changed but rehashed history cannot be extended.
	if err := os.WriteFile(second, []byte(delta+"\n-- edited manually\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
		t.Fatal(err)
	}
	hash = fixtureContent(t, sum)
	another, _ := codegen.NewResourceField("details", "string")
	rs[1].Fields = append(rs[1].Fields, another)
	if _, _, err := inspectResourceHistory(root, cfg, rs, true); err == nil || fileExists(filepath.Join(dir, "004_add_resources.sql")) || fixtureContent(t, sum) != hash {
		t.Fatal("changed a manually edited history", err)
	}
}

func TestSQLiteDeltaRejectsUnsafeFields(t *testing.T) {
	if findAtlasBin() == "" {
		t.Skip("requires Atlas")
	}
	for name, mutate := range map[string]func(*resourceSpec){
		"new required":              func(r *resourceSpec) { r.Fields[1].Required = true },
		"new global unique":         func(r *resourceSpec) { r.Fields[1].Column.Unique = true },
		"new required relationship": func(r *resourceSpec) { r.Fields[1].Reference = r.Fields[0].Reference; r.Fields[1].Required = true },
		"retyped":                   func(r *resourceSpec) { r.Fields[2].Kind = "int64" },
		"rebound":                   func(r *resourceSpec) { r.Fields[0].Column.ColumnName = "supervisor" },
		"swapped aliases": func(r *resourceSpec) {
			r.Fields[0].Column.ColumnName, r.Fields[1].Column.ColumnName = "extra", "manager"
		},
		"optional made mandatory": func(r *resourceSpec) { r.Fields[0].Required = true },
	} {
		t.Run(name, func(t *testing.T) {
			r := referenceModel(t)[1]
			base, _ := codegen.NewResourceField("credit", "uint64")
			r.Fields = append(r.Fields, base)
			rs := []*resourceSpec{r}
			body, err := codegen.ModelSQLiteMigration(rs)
			if err != nil {
				t.Fatal(err)
			}
			extra, _ := codegen.NewResourceField("extra", "string")
			r.Fields = []resourceField{r.Fields[0], extra, r.Fields[1]}
			mutate(r)
			if sql, err := sqliteModelDelta(rs, [][]byte{body}); err == nil && len(sql) > 0 {
				t.Fatalf("unsafe migration:\n%s", sql)
			}
		})
	}
}

func TestSQLiteDeltaRejectsUnknownRegistry(t *testing.T) {
	root, _, rs := modelDeltaFixture(t)
	body := fixtureContent(t, filepath.Join(migrationDir(root), "001_create_people.sql"))
	r := rs[1]
	active, _ := codegen.NewResourceField("enabled", "bool")
	r.Fields = append(r.Fields, active)
	delta, err := sqliteModelDelta([]*resourceSpec{r}, [][]byte{[]byte(body)})
	if err != nil || len(delta) == 0 {
		t.Fatalf("no pending change: %v", err)
	}
	for _, change := range []string{"DELETE FROM __sf_resource_types", "UPDATE __sf_resource_types SET field_types='unreviewed'"} {
		db := referenceDB(t, ":memory:", nil)
		if _, err := db.Exec(body + change); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(delta)); err == nil || !strings.Contains(err.Error(), "NOT NULL") {
			t.Fatal("unverified types were silently registered", err)
		}
	}
}
