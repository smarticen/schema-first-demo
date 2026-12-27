package cli

import (
	"slices"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestSQLiteReferenceActiveUnique(t *testing.T) {
	resources := referenceModel(t)
	entry := resources[0]
	entry.Fields[1].Column.Unique = true
	slug, _ := codegen.NewResourceField("slug", "string")
	slug.Column.Unique = true
	entry.Fields = append(entry.Fields, slug)
	db := referenceDB(t, ":memory:", resources)
	for _, step := range []struct{ sql, reject string }{
		{"INSERT INTO people(id,created_at,updated_at) VALUES('p','',''),('q','','')", ""},
		// Multiple rows may leave an optional one-to-one relationship empty.
		{"INSERT INTO entries(id,created_at,updated_at,owner,slug) VALUES('a','','','p','x'),('b','','','p','y')", ""},
		{"UPDATE entries SET reviewer='q' WHERE id='a'", ""},
		{"UPDATE entries SET reviewer='q' WHERE id='b'", "UNIQUE constraint failed: entries.reviewer"},
		{"UPDATE entries SET status=2 WHERE id='a'", ""},
		{"UPDATE entries SET reviewer='q' WHERE id='b'", ""},
		{"UPDATE entries SET status=1 WHERE id='a'", "UNIQUE constraint failed: entries.reviewer"},
		// Scalar uniqueness is still global, even after a soft delete.
		{"UPDATE entries SET slug='x' WHERE id='b'", "UNIQUE constraint failed: entries.slug"},
		{"UPDATE entries SET reviewer='' WHERE id='b'", ""},
		{"UPDATE entries SET status=1 WHERE id='a'", ""},
	} {
		_, err := db.Exec(step.sql)
		if (step.reject == "" && err != nil) || (step.reject != "" && (err == nil || !strings.Contains(err.Error(), step.reject))) {
			t.Fatalf("%s: expected %q, got %v", step.sql, step.reject, err)
		}
	}
	if err := checkStarterStorage(db, entry); err != nil {
		t.Fatal(err)
	}
	entry.Fields[1].Column.Unique = false
	if err := checkStarterStorage(db, entry); err == nil || !strings.Contains(err.Error(), "SQLite types") {
		t.Fatalf("removing one-to-one declaration did not change signature: %v", err)
	}
}

func TestSQLiteReferenceUniqueTogether(t *testing.T) {
	resources := referenceModel(t)
	entry := resources[0]
	entry.Fields[1].Required = true
	// Physical aliases in model-declared order, not field order.
	entry.UniqueTogether = []string{"reviewer", "owner"}
	db := referenceDB(t, ":memory:", resources)
	if _, err := db.Exec(`INSERT INTO people(id,created_at,updated_at) VALUES('p','',''),('q','',''),('r','','');
INSERT INTO entries(id,created_at,updated_at,owner,reviewer)
VALUES('a','','','p','q'),('b','','','p','r'),('c','','','r','q')`); err != nil {
		t.Fatal(err)
	}
	const insert = "INSERT INTO entries(id,created_at,updated_at,owner,reviewer) VALUES('d','','','p','q')"
	for _, stmt := range []string{insert, "UPDATE entries SET reviewer='q' WHERE id='b'"} {
		if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed: entries.reviewer, entries.owner") {
			t.Fatalf("duplicate live pair accepted: %s: %v", stmt, err)
		}
	}
	if _, err := db.Exec("UPDATE entries SET status=2 WHERE id='a';" + insert); err != nil {
		t.Fatalf("soft delete failed to release a relationship: %v", err)
	}
	if err := checkStarterStorage(db, entry); err != nil {
		t.Fatal(err)
	}
	slices.Reverse(entry.UniqueTogether)
	if err := checkStarterStorage(db, entry); err == nil || !strings.Contains(err.Error(), "SQLite types") {
		t.Fatalf("reordered relationship key did not change signature: %v", err)
	}
}

func TestSQLiteReferenceUniqueIndexDrift(t *testing.T) {
	resources := referenceModel(t)
	entry := resources[0]
	entry.Fields[1].Required = true
	entry.UniqueTogether = []string{"owner", "reviewer"}
	db := referenceDB(t, ":memory:", resources)
	idx := entry.ActiveUniqueIndexes()[0]
	drop := "DROP INDEX " + idx.Name + ";"
	for _, stmt := range []string{
		drop,
		strings.Replace(idx.SQL, "status = 1", "status = 2", 1),
		drop + idx.SQL + "; CREATE UNIQUE INDEX global_key ON entries(reviewer,owner)",
		"DROP INDEX global_key; CREATE UNIQUE INDEX sf_unique_entries__obsolete ON entries(id)",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
		if err := checkStarterStorage(db, entry); err == nil || !strings.Contains(err.Error(), "uniqueness mismatch") {
			t.Fatalf("unrecognized index drift after %s: %v", stmt, err)
		}
	}
	if _, err := db.Exec("DROP INDEX sf_unique_entries__obsolete; CREATE INDEX user_lookup ON entries(reviewer,owner)"); err != nil {
		t.Fatal(err)
	}
	if err := checkStarterStorage(db, entry); err != nil {
		t.Fatalf("unrelated lookup index rejected: %v", err)
	}
}
