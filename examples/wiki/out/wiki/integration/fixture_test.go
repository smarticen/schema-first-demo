package integration

import (
	"context"
	"database/sql"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/data"
	"os"
	"path/filepath"
	"testing"
)

type fixture struct {
	biz.Store
	db   *sql.DB
	port *data.Data
}

func (store *fixture) exec(ctx context.Context, query string) error {
	_, err := store.db.ExecContext(ctx, query)
	return err
}
func newTestData(test *testing.T) *fixture {
	test.Helper()
	path := filepath.Join(test.TempDir(), "test.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = conn.Close() })
	schema, err := os.ReadFile("../internal/data/sql/snapshot/schema.sql")
	if err != nil {
		test.Fatal(err)
	}
	if _, err = conn.Exec(string(schema)); err != nil {
		test.Fatal(err)
	}
	port, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: "sqlite", Source: path}})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(cleanup)
	return &fixture{biz.NewState(port), conn, port}
}
