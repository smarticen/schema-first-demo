package data

import (
	stdsql "database/sql"
	migrations "example.com/todo/schema/sql"
	"testing"

	"example.com/todo/internal/conf"
	"example.com/todo/internal/data/db"

	_ "modernc.org/sqlite"
)

func TestSQLiteConnectionDefaults(t *testing.T) {
	t.Setenv("TODO_DB_POOL_SIZE", "32")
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
