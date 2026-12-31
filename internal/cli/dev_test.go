package cli

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unsetDevDatabase(t *testing.T) {
	t.Helper()
	t.Setenv("KRATOS_DATABASE_SOURCE", "")
	if err := os.Unsetenv("KRATOS_DATABASE_SOURCE"); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaDevSQLiteScope(t *testing.T) {
	unsetDevDatabase(t)
	source := t.TempDir()
	out := filepath.Join(source, "out", "demo")
	want := filepath.Join(source, "data", "demo.db")
	for _, tc := range []struct{ target, driver, business, expected string }{
		{targetGo, "sqlite", "app", want},
		{targetFullStack, "sqlite", "app", want},
		{targetTypeScript, "sqlite", "app", ""},
		{targetGo, "sqlite", "", ""},
		{targetGo, "postgres", "app", ""},
		{targetGo, "mysql", "app", ""},
		{targetGo, dbNone, "app", ""},
	} {
		cfg := &ProjectConfig{Name: "demo", Target: tc.target, DB: tc.driver, Codegen: CodegenConfig{BusinessDir: tc.business}}
		if got, err := schemaDevSQLite(source, out, cfg); err != nil || got != tc.expected {
			t.Errorf("%+v: got %q, %v", tc, got, err)
		}
	}
}

func TestSchemaDevSQLiteProtectsExistingOutput(t *testing.T) {
	unsetDevDatabase(t)
	for _, outputDir := range []string{"out/demo", "custom"} {
		t.Run(outputDir, func(t *testing.T) {
			source := t.TempDir()
			out := filepath.Join(source, "custom")
			old := filepath.Join(source, outputDir, "data", "demo.db")
			next := filepath.Join(source, "data", "demo.db")
			writeDraftFixture(t, filepath.Join(source, "sf.yaml"), "name: demo\ngo_module: example.com/demo\ndb: sqlite\ncodegen:\n  business_dir: app\n")
			writeDraftFixture(t, old, "existing data")
			if err := DevTo(source, out); err == nil || !strings.Contains(err.Error(), old) || !strings.Contains(err.Error(), next) {
				t.Fatalf("expected both database paths in startup error, got %v", err)
			}
			if data, err := os.ReadFile(old); err != nil || string(data) != "existing data" {
				t.Fatalf("existing database changed: %v", err)
			}
			if _, err := os.Stat(next); !os.IsNotExist(err) {
				t.Fatalf("unexpected new database: %v", err)
			}
			cfg, err := LoadConfig(source)
			if err != nil {
				t.Fatal(err)
			}
			t.Run("explicit source", func(t *testing.T) {
				t.Setenv("KRATOS_DATABASE_SOURCE", filepath.Join(source, "explicit.db"))
				if path, err := schemaDevSQLite(source, out, cfg); err != nil || path != "" {
					t.Fatalf("explicit database overridden: %q, %v", path, err)
				}
			})
			writeDraftFixture(t, next, "restored")
			if path, err := schemaDevSQLite(source, out, cfg); err != nil || path != next {
				t.Fatalf("restored database ignored: %q, %v", path, err)
			}
		})
	}
}

func TestSchemaDevSQLiteSurvivesRebuild(t *testing.T) {
	unsetDevDatabase(t)
	source := filepath.Join(t.TempDir(), "source 示例")
	cfg := &ProjectConfig{Name: "demo", Target: targetGo, DB: "sqlite", Codegen: CodegenConfig{BusinessDir: "app"}}
	for i, out := range []string{filepath.Join(source, "out", "demo"), t.TempDir()} {
		dir := filepath.Join(source, "schema", "sql", "migrations")
		writeDraftFixture(t, filepath.Join(out, "configs", "config.yaml"), "data:\n  database:\n    driver: sqlite\n    source: ${DATABASE_SOURCE:./data/demo.db}\n")
		writeDraftFixture(t, filepath.Join(dir, "001_create.sql"), "CREATE TABLE entries (id INTEGER PRIMARY KEY);")
		if _, err := atlas(out, "migrate", "hash", "--dir", migrationURL(dir)); err != nil {
			t.Fatal(err)
		}
		path, err := schemaDevSQLite(source, out, cfg)
		if err != nil || path != filepath.Join(source, "data", "demo.db") {
			t.Fatalf("database path %q, %v", path, err)
		}
		if err := migrateDev(out, dir, "KRATOS_DATABASE_SOURCE="+path); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			// An explicit SQLite file URI must address the same database.
			uri := "file:" + strings.ReplaceAll(filepath.ToSlash(path), " ", "%20") + "?mode=rw"
			if err := migrateDev(out, dir, "KRATOS_DATABASE_SOURCE="+uri); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.Stat(filepath.Join(out, "data")); !os.IsNotExist(err) {
			t.Fatalf("development data leaked into generated project: %v", err)
		}
		db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=rw")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			_, err = db.Exec("INSERT INTO entries VALUES (42)")
		} else {
			var value int
			err = db.QueryRow("SELECT id FROM entries").Scan(&value)
			if value != 42 {
				t.Errorf("lost data after regeneration: %d", value)
			}
		}
		if closeErr := db.Close(); closeErr != nil || err != nil {
			t.Fatalf("database operation: %v, close: %v", err, closeErr)
		}
		if err := os.RemoveAll(out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSelectableDevHistory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ATLAS_DATABASE_URL", "")
	dir := filepath.Join(root, "schema", "sql", "sqlite", "migrations")
	for _, folder := range []string{dir, filepath.Join(root, "configs")} {
		if err := os.MkdirAll(folder, 0755); err != nil {
			t.Fatal(err)
		}
	}
	const config = "data:\n  database:\n    driver: ${DATABASE_DRIVER:sqlite}\n    source: ${DATABASE_SOURCE:./data/notes.db}\n"
	if err := os.WriteFile(filepath.Join(root, "configs", "config.yaml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	if err := migrateDev(root, dir, "OTHER=value"); err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("default directory: %v", err)
	}
	for _, driver := range []string{"pgx", "postgres"} {
		setting := "KRATOS_DATABASE_DRIVER=" + driver
		if err := migrateDev(root, dir, setting); err == nil || !strings.Contains(err.Error(), "KRATOS_DATABASE_SOURCE") {
			t.Fatalf("missing DSN: %v", err)
		}
		want := filepath.Join(root, "schema", "sql", "postgres", "migrations")
		if err := migrateDev(root, dir, setting, "KRATOS_DATABASE_SOURCE=postgres://localhost/notes"); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("server directory: %v", err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "data", "notes.db")); !os.IsNotExist(err) {
		t.Fatal("unexpected SQLite database")
	}
}
