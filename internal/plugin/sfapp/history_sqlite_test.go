package sfapp

import (
	"database/sql"
	"os/exec"
	"path/filepath"
	"testing"

	"schema-first-demo/internal/codegen"
)

func TestSQLiteIncrementalHistory(t *testing.T) {
	if _, err := exec.LookPath("atlas"); err != nil {
		t.Skip("requires atlas")
	}
	// Atlas shares its SQLite migration lock across databases in the same
	// temporary directory. This fixture has no deployment database to share.
	locks := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, locks)
	}
	cfg := Config{Project: t.TempDir(), DB: "sqlite"}
	file := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	plain := historyResources(true)
	plain[1].Fields[1].Reference = nil
	plain[1].Fields[0].Name = "caption"
	plain[1].Fields[0].Column.ColumnName = "caption"
	for i, resources := range [][]*codegen.ResourceSpec{
		historyResources(false), historyResources(true), plain[1:], plain[1:], nil, nil,
	} {
		next := t.TempDir()
		if err := renderProjectMigrations(next, cfg, resources); err != nil {
			t.Fatalf("v%d: %v", i+1, err)
		}
		dir := filepath.Join(next, sqlRoot)
		if err := runGoTool(dir, "atlas", "migrate", "apply", "--dir", "file://migrations", "--url", "sqlite://"+filepath.ToSlash(file)+"?_fk=1"); err != nil {
			t.Fatal(err)
		}
		migrations, err := filepath.Glob(filepath.Join(dir, "migrations", "*.sql"))
		if err != nil || len(migrations) != []int{1, 2, 3, 3, 4, 4}[i] {
			t.Fatalf("unexpected history at step %d: %v %v", i, migrations, err)
		}
		switch i {
		case 0:
			if _, err := db.Exec("INSERT INTO documents(id,title,created_at,updated_at) VALUES ('one','old','2025','2025')"); err != nil {
				t.Fatal(err)
			}
		case 1:
			if _, err := db.Exec("UPDATE documents SET workspace_id='missing'"); err == nil {
				t.Fatal("missing foreign resource accepted")
			}
		case 2:
			if _, err := db.Exec("UPDATE documents SET workspace_id='free'"); err != nil {
				t.Fatal(err)
			}
			var title string
			if err := db.QueryRow("SELECT caption FROM documents WHERE id='one'").Scan(&title); err != nil || title != "old" {
				t.Fatalf("lost row: %s %v", title, err)
			}
		}
		cfg.Project = next
	}
}
