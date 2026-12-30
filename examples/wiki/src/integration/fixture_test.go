package integration

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"example.com/wiki/app/internal/biz"
	gen "example.com/wiki/internal/biz"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/data"
)

type fixture struct {
	biz.Store
	db   *sql.DB
	work *biz.Workspace
	deps gen.Dependencies
}

func (store *fixture) exec(ctx context.Context, query string) error {
	_, err := store.db.ExecContext(ctx, query)
	return err
}

// Every scenario owns a real database with separate connections. Keep only
// the empty migrated bytes, so all scenarios exercise identical FTS triggers,
// foreign keys and indexes without replaying every migration 60+ times.
var baseline struct {
	sync.Once
	schema []byte
	err    error
}

func migrateFixture(path string) ([]byte, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec("BEGIN;\n" + data.SchemaSQL + "\nCOMMIT;")
	closeErr := db.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return os.ReadFile(path)
}
func newTestData(test testing.TB) *fixture {
	test.Helper()
	path := filepath.Join(test.TempDir(), "test.db")
	baseline.Do(func() { baseline.schema, baseline.err = migrateFixture(filepath.Join(test.TempDir(), "schema.db")) })
	if baseline.err != nil {
		test.Fatal(baseline.err)
	}
	if err := os.WriteFile(path, baseline.schema, 0600); err != nil {
		test.Fatal(err)
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = conn.Close() })
	port, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: "sqlite", Source: path}})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(cleanup)
	d := gen.Dependencies{
		Statements: port, Events: gen.NewEventBus(),
		SpaceRepo: data.NewSpaceRepo(port), SourceRepo: data.NewSourceRepo(port),
		WikiPageRepo: data.NewWikiPageRepo(port), MetaSchemaRepo: data.NewMetaSchemaRepo(port),
	}
	spaces := gen.NewSpaceUsecase(d.SpaceRepo, port, d.Events, gen.NewAuditUsecase(d.Events))
	d.Space = spaces
	d.Source = gen.NewSourceUsecase(d.SourceRepo, d.Events, spaces)
	d.WikiPage = gen.NewWikiPageUsecase(d.WikiPageRepo, d.Events, spaces)
	d.MetaSchema = gen.NewMetaSchemaUsecase(d.MetaSchemaRepo, d.Events, spaces)
	return &fixture{Store: biz.NewState(port), db: conn, work: biz.Build(d).(*biz.Workspace), deps: d}
}
