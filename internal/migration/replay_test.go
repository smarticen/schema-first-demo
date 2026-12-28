package migration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/dbsnapshot"
)

func TestReplaySQLite(t *testing.T) {
	if _, err := exec.LookPath("atlas"); err != nil {
		t.Skip("atlas not installed")
	}
	work := t.TempDir()
	t.Chdir(work)
	deployment := filepath.Join(work, "production.db")
	t.Setenv("ATLAS_DATABASE_URL", "sqlite://"+deployment)

	const dir = "migrations [test]"
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, sql string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0644); err != nil {
			t.Fatal(err)
		}
	}
	hash := func() {
		t.Helper()
		if _, err := Atlas("atlas").Run("", nil, "migrate", "hash", "--dir", historyURL(filepath.Join(work, dir))); err != nil {
			t.Fatal(err)
		}
	}
	write("001_create.sql", "CREATE TABLE rows (id INTEGER PRIMARY KEY); INSERT INTO rows VALUES (1);")
	if _, _, err := ReplaySQLite(dir, "test"); err == nil || !strings.Contains(err.Error(), "missing atlas.sum") {
		t.Fatalf("expected missing checksum, got %v", err)
	}
	hash()
	write("002_title.sql", "ALTER TABLE rows ADD COLUMN title TEXT; UPDATE rows SET title = 'one';")
	if _, _, err := ReplaySQLite(dir, "test"); err == nil {
		t.Fatal("accepted unchecked migration")
	}
	hash()
	ddl, meta, err := ReplaySQLite(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	var schema dbsnapshot.Schema
	if err := json.Unmarshal(meta, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Name != "test" || len(schema.Tables) != 1 || !schema.TableColumnMap()["rows"]["title"] {
		t.Fatalf("unexpected metadata: %s", meta)
	}
	if !strings.Contains(string(ddl), "title TEXT") || strings.Contains(string(ddl), "UPDATE") || strings.Contains(string(ddl), "atlas_schema_revisions") {
		t.Fatalf("unexpected DDL: %s", ddl)
	}
	write("003_invalid.sql", "INSERT INTO rows (id) VALUES (1);")
	hash()
	if _, _, err := ReplaySQLite(dir, "test"); err == nil {
		t.Fatal("accepted invalid DML")
	}
	if _, err := os.Stat(deployment); !os.IsNotExist(err) {
		t.Fatalf("deployment database should be untouched, got %v", err)
	}
}
