package integration

import (
	"context"
	"database/sql"
	"path/filepath"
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
func newTestData(test *testing.T) *fixture {
	test.Helper()
	path := filepath.Join(test.TempDir(), "test.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = conn.Close() })
	if _, err = conn.Exec(data.SchemaSQL); err != nil {
		test.Fatal(err)
	}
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
