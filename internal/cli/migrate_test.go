package cli

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionedDataMigrations(t *testing.T) {
	root := t.TempDir()
	dir := migrationDir(root)
	for _, d := range []string{dir, filepath.Join(root, "configs")} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	hash := func() {
		t.Helper()
		if _, err := atlas(root, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "configs", "config.yaml"), "data:\n  database:\n    driver: sqlite\n    source: ${DATABASE_SOURCE:./data/dev.db}\n")
	t.Setenv("KRATOS_DATABASE_SOURCE", "./data/test.db")
	first := filepath.Join(dir, "001_create.sql")
	write(first, "CREATE TABLE tasks (id INTEGER PRIMARY KEY, score INTEGER NOT NULL); INSERT INTO tasks VALUES (1, 7);")
	hash()
	if err := migrateDev(root, migrationDir(root)); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "data", "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("INSERT INTO tasks VALUES (2, 10)"); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(dir, "002_backfill.sql")
	write(second, `ALTER TABLE tasks ADD COLUMN points INTEGER NOT NULL DEFAULT 0;
 UPDATE tasks SET points = score * 2, score = score + 1;
 CREATE INDEX by_points ON tasks(points);
 CREATE VIEW totals AS SELECT SUM(points) AS total FROM tasks;`)
	if _, _, err := replaySQLite(dir, "tasks"); err == nil {
		t.Fatal("accepted unreviewed migration")
	}
	hash()
	sc, ddl, err := replaySQLite(dir, "tasks")
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Tables) != 1 || !sc.TableColumnMap()["tasks"]["points"] {
		t.Fatalf("unexpected schema: %+v", sc)
	}
	for _, needle := range []string{"atlas_schema_revisions", "UPDATE tasks", "INSERT INTO"} {
		if strings.Contains(string(ddl), needle) {
			t.Fatalf("snapshot includes %s", needle)
		}
	}
	for _, needle := range []string{"CREATE INDEX by_points", "CREATE VIEW totals"} {
		if !strings.Contains(string(ddl), needle) {
			t.Fatalf("snapshot missing %s", needle)
		}
	}
	for i := 0; i < 2; i++ {
		if err := migrateDev(root, migrationDir(root)); err != nil {
			t.Fatal(err)
		}
		var score, total int
		if err := db.QueryRow("SELECT score, total FROM tasks, totals WHERE id=2").Scan(&score, &total); err != nil {
			t.Fatal(err)
		}
		if score != 11 || total != 34 {
			t.Fatalf("incorrect backfill score=%d total=%d", score, total)
		}
	}
	write(filepath.Join(dir, "003_invalid.sql"), "UPDATE missing_table SET x = 0;")
	hash()
	if _, _, err := replaySQLite(dir, "tasks"); err == nil {
		t.Fatal("invalid DML passed validation")
	}
}
