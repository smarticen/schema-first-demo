package cli

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

// Use physical aliases and put the child first. The parent also has an
// optional self-reference, so neither file order nor an acyclic graph suffices.
func referenceModel(t *testing.T) []*resourceSpec {
	t.Helper()
	const personType = "directory.example.org/Person"
	ref := func(name, column string, required bool) resourceField {
		f, ok := codegen.NewResourceField(name, "string")
		if !ok {
			t.Fatal("missing string column")
		}
		f.Column.ColumnName = column
		f.Reference = &codegen.ResourceReference{Type: personType}
		f.Required = required
		return f
	}
	resources := []*resourceSpec{
		{Name: "entry", Type: "Entry", Table: "entries", Starter: true, SoftDelete: true,
			Fields: []resourceField{ref("owner_id", "owner", true), ref("reviewer_id", "reviewer", false)}},
		{Name: "person", Type: "Person", Table: "people", Starter: true, SoftDelete: true, ResourceType: personType,
			Fields: []resourceField{ref("manager_id", "manager", false)}},
	}
	if err := codegen.ResolveReferences(resources); err != nil {
		t.Fatal(err)
	}
	return resources
}

func referenceDB(t *testing.T, path string, resources []*resourceSpec) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		t.Fatal(err)
	}
	if len(resources) != 0 {
		ddl, err := codegen.InitialSQLiteMigrations("", resources)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(ddl)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestSQLiteReferenceLifecycle(t *testing.T) {
	resources := referenceModel(t)
	db := referenceDB(t, ":memory:", resources)
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	reject := func(statement, reason string) {
		t.Helper()
		if _, err := db.Exec(statement); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: expected %s, got %v", statement, reason, err)
		}
	}
	const missing, used = "sf_reference_missing", "sf_reference_in_use"
	const add = "INSERT INTO entries(id,created_at,updated_at,owner) VALUES('e','','',"
	reject(add+"'')", missing)
	reject(add+"'p')", missing)
	exec("INSERT INTO people(id,created_at,updated_at) VALUES('p','',''),('q','','')")
	exec("UPDATE people SET manager='p' WHERE id='p'")
	exec(add + "'p')")
	reject("UPDATE people SET status=2 WHERE id='p'", used)
	reject("DELETE FROM people WHERE id='p'", used)
	reject("UPDATE people SET id='other' WHERE id='p'", used)
	reject("UPDATE entries SET owner='missing'", missing)
	reject("UPDATE entries SET reviewer='missing'", missing)
	exec("UPDATE entries SET owner='q',reviewer='p'")
	reject("UPDATE people SET status=2 WHERE id='p'", used)
	exec("UPDATE entries SET reviewer=''")
	exec("UPDATE people SET status=2 WHERE id='p'")
	reject("UPDATE entries SET owner='p'", missing)
	reject("UPDATE people SET status=2 WHERE id='q'", used)
	exec("UPDATE entries SET status=2")
	exec("UPDATE people SET status=2 WHERE id='q'")
	reject("UPDATE entries SET status=1", missing)
	for _, r := range resources {
		if err := checkStarterStorage(db, r); err != nil {
			t.Fatalf("valid %s state: %v", r.Table, err)
		}
	}
}

func TestSQLiteReferenceHistoryDrift(t *testing.T) {
	resources := referenceModel(t)
	entry := resources[0]
	db := referenceDB(t, ":memory:", resources)
	check := func(want string) {
		t.Helper()
		if err := checkStarterStorage(db, entry); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	}
	owner := &entry.Fields[0]
	owner.Required = false
	check("SQLite types")
	owner.Required = true
	owner.Reference.Table = "others"
	check("SQLite types")
	owner.Reference.Table = "people"
	if _, err := db.Exec("CREATE TRIGGER local_audit AFTER UPDATE ON entries BEGIN SELECT 1; END;"); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, entry); err != nil {
		t.Fatalf("unrelated user trigger treated as generated: %v", err)
	}
	if _, err := db.Exec("CREATE TRIGGER sf_ref_entries__stale__insert AFTER INSERT ON entries BEGIN SELECT 1; END;"); err != nil {
		t.Fatal(err)
	}
	check("unexpected SQLite reference triggers")
	if _, err := db.Exec("DROP TRIGGER sf_ref_entries__stale__insert"); err != nil {
		t.Fatal(err)
	}
	trigger := entry.ReferenceTriggers()[0]
	drop := fmt.Sprintf("DROP TRIGGER %q;", trigger.Name)
	if _, err := db.Exec(drop); err != nil {
		t.Fatal(err)
	}
	check("trigger")
	if _, err := db.Exec(fmt.Sprintf("CREATE TRIGGER %q AFTER INSERT ON entries BEGIN SELECT 1; END;", trigger.Name)); err != nil {
		t.Fatal(err)
	}
	check("trigger")
	// Restoring the trigger after loading stale rows is not a valid migration.
	if _, err := db.Exec(drop + "INSERT INTO entries(id,owner,created_at,updated_at) VALUES('x','lost','','');" + trigger.SQL); err != nil {
		t.Fatal(err)
	}
	check("missing or deleted parent")
}

func TestSQLiteReferenceConcurrentCreateAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.db")
	resources := referenceModel(t)
	writer := referenceDB(t, path, resources)
	if _, err := writer.Exec("PRAGMA journal_mode=WAL"); err != nil {
		t.Fatal(err)
	}
	other := referenceDB(t, path, nil)
	for i := range 32 {
		id := fmt.Sprintf("parent-%d", i)
		if _, err := writer.Exec("INSERT INTO people(id,created_at,updated_at) VALUES(?,'','')", id); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		created := make(chan error, 1)
		go func() {
			<-start
			_, err := writer.Exec("INSERT INTO entries(id,owner,created_at,updated_at) VALUES(?,?,'','')", id, id)
			created <- err
		}()
		close(start)
		_, deleted := other.Exec("UPDATE people SET status=2 WHERE id=?", id)
		added := <-created
		switch {
		case added == nil && deleted != nil && strings.Contains(deleted.Error(), "sf_reference_in_use"):
		case deleted == nil && added != nil && strings.Contains(added.Error(), "sf_reference_missing"):
		default:
			t.Fatalf("concurrent write was not atomic, create=%v delete=%v", added, deleted)
		}
	}
	if err := checkStarterStorage(writer, resources[0]); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteReferenceMigrationReplay(t *testing.T) {
	if findAtlasBin() == "" {
		t.Skip("requires Atlas")
	}
	resources := referenceModel(t)
	project := t.TempDir()
	dir := migrationDir(project)
	if err := publishInitialMigration(project, dir, "", resources); err != nil {
		t.Fatal(err)
	}
	sql, _, err := inspectHistory(dir, &ProjectConfig{Name: "directory", DB: "sqlite"}, resources...)
	if err != nil || !strings.Contains(string(sql), "sf_reference_in_use") {
		t.Fatalf("incomplete storage snapshot: %v", err)
	}
	first := filepath.Join(dir, "001_create_resources.sql")
	before, sum := fixtureContent(t, first), fixtureContent(t, filepath.Join(dir, "atlas.sum"))
	if err := publishInitialMigration(project, dir, "", resources[1:]); err == nil {
		t.Fatal("existing multi-resource history overwritten")
	}
	if fixtureContent(t, first) != before || fixtureContent(t, filepath.Join(dir, "atlas.sum")) != sum {
		t.Fatal("changed existing history")
	}
}
