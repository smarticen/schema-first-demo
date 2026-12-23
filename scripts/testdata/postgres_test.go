package checkout

import (
	"database/sql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"os"
	"testing"
)

func openTestDB(t *testing.T) *sql.DB {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("requires isolated TEST_DATABASE_DSN")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{uuid.NewString()}.Sanitize()
	cfg.RuntimeParams["search_path"] = schema
	pool := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { pool.Close() })
	if _, err = pool.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	return pool
}
func installDeferredConstraint(t *testing.T, pool *sql.DB) {
	_, err := pool.Exec("CREATE TABLE parent AS SELECT id FROM stock; ALTER TABLE parent ADD PRIMARY KEY(id); ALTER TABLE stock ADD FOREIGN KEY(id) REFERENCES parent(id) DEFERRABLE INITIALLY DEFERRED")
	if err != nil {
		t.Fatal(err)
	}
}
