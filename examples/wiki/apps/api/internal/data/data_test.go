package data

import (
	stdsql "database/sql"
	migrations "example.com/wiki/schema/sql"
	"strings"
	"testing"

	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/queries"

	_ "modernc.org/sqlite"
)

func TestDatabaseDriverSelection(t *testing.T) {
	// Reject an invalid pool size before Ping, without a database server.
	t.Setenv("WIKI_DB_POOL_SIZE", "1")
	for driver, want := range map[string]string{
		"postgres": "WIKI_DB_POOL_SIZE must be at least 2",
		"pgx":      "WIKI_DB_POOL_SIZE must be at least 2",
		"mysql":    "unsupported database driver",
	} {
		_, closeDB, err := NewData(&conf.Data{Database: &conf.Data_Database{
			Driver: driver, Source: "postgres://127.0.0.1/pool_test?sslmode=disable",
		}})
		if closeDB != nil {
			closeDB()
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("driver %q: got %v, want %s", driver, err, want)
		}
	}
}

func TestSQLiteConnectionDefaults(t *testing.T) {
	t.Setenv("WIKI_DB_POOL_SIZE", "32")
	for _, tc := range []struct {
		source               string
		timeout, foreignKeys int
	}{
		{":memory:", 2000, 1},
		{"file::memory:?cache=shared&_busy_timeout=17", 17, 1},
		{":memory:?_timeout=0&_fk=off", 0, 0},
		{":memory:?_pragma=busy_timeout(31)&_pragma=foreign_keys(0)", 31, 0},
	} {
		t.Run(tc.source, func(t *testing.T) {
			d, closeDB, err := NewData(&conf.Data{Database: &conf.Data_Database{Source: tc.source}})
			if err != nil {
				t.Fatal(err)
			}
			defer closeDB()
			if got := d.db.Stats().MaxOpenConnections; got != 1 {
				t.Fatalf("SQLite max open connections = %d, want 1", got)
			}
			d.db.SetMaxIdleConns(0) // Ensure each PRAGMA runs on a new connection.
			var timeout, foreignKeys int
			if err := d.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != tc.timeout {
				t.Fatalf("busy_timeout = %d, want %d, err = %v", timeout, tc.timeout, err)
			}
			if err := d.db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != tc.foreignKeys {
				t.Fatalf("foreign_keys = %d, want %d, err = %v", foreignKeys, tc.foreignKeys, err)
			}
		})
	}
}

func newTestData(t *testing.T) *Data {
	t.Helper()
	conn, err := stdsql.Open("sqlite", "file:"+t.Name()+"?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(migrations.SQLite()); err != nil {
		t.Fatalf("apply schema: %v", err)
	}
	return &Data{db: conn, queries: db.New(conn), dialect: "sqlite"}
}
