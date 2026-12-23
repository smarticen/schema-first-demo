package checkout

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *sql.DB {
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "store.db")+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}
func installDeferredConstraint(t *testing.T, pool *sql.DB) {
	if _, err := pool.Exec("CREATE TABLE parent(id TEXT PRIMARY KEY); CREATE TABLE deferred(id TEXT REFERENCES parent(id) DEFERRABLE INITIALLY DEFERRED); CREATE TRIGGER fail_commit AFTER INSERT ON stock BEGIN INSERT INTO deferred VALUES(new.id); END"); err != nil {
		t.Fatal(err)
	}
}
