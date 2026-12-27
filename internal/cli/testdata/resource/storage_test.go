package data

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"example.com/app/internal/conf"
)

func TestDeployedTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deployed.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	migration, err := os.ReadFile("sql/migrations/001_create_entries.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	exec("INSERT INTO entries(id,balance,created_at,updated_at) VALUES('old',-1,'','')")
	c := &conf.Data{Database: &conf.Data_Database{Source: path}}
	_, cleanup, err := NewCheckedData(c)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	// A matching type catalog cannot replace the actual columns.
	exec("ALTER TABLE entries RENAME COLUMN balance TO old_balance")
	if _, cleanup, err := NewCheckedData(c); err == nil {
		cleanup()
		t.Fatal("accepted missing physical column")
	}
	exec("ALTER TABLE entries RENAME COLUMN old_balance TO balance")
	for _, change := range []string{
		"UPDATE __sf_resource_types SET field_types = replace(field_types, 'balance:int64', 'balance:uint64')",
		"DELETE FROM __sf_resource_types",
		"DROP TABLE __sf_resource_types",
	} {
		exec(change)
		if _, cleanup, err := NewCheckedData(c); err == nil {
			cleanup()
			t.Fatalf("unverified database accepted after %s", change)
		}
		var balance int64
		if err := db.QueryRow("SELECT balance FROM entries WHERE id='old'").Scan(&balance); err != nil || balance != -1 {
			t.Fatalf("changed old row: %v, %d", err, balance)
		}
	}
}
