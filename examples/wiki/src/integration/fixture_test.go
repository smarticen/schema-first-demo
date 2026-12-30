package integration

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	sourcepb "example.com/wiki/api/source/v1"
	spacepb "example.com/wiki/api/space/v1"
	"example.com/wiki/app/internal/biz"
	gen "example.com/wiki/internal/biz"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/data"
	"example.com/wiki/internal/service"
)

type fixture struct {
	biz.Store
	db   *fixtureDB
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

// A test can inject failures or observe the same committed database using
// an independent pool. Keep bind values separate in both drivers.
type fixtureDB struct {
	*sql.DB
	postgres bool
}

func (db *fixtureDB) bind(query string, count int) string {
	if !db.postgres || count == 0 {
		return query
	}
	var b strings.Builder
	for i := 1; i <= count; i++ {
		prefix, rest, found := strings.Cut(query, "?")
		if !found {
			break
		}
		b.WriteString(prefix)
		b.WriteByte('$')
		b.WriteString(strconv.Itoa(i))
		query = rest
	}
	b.WriteString(query)
	return b.String()
}

func (db *fixtureDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.DB.ExecContext(ctx, db.bind(query, len(args)), args...)
}

func (db *fixtureDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.DB.QueryRowContext(ctx, db.bind(query, len(args)), args...)
}

func (f *fixture) lexicalMode() string {
	if f.db.postgres {
		return "postgresql"
	}
	return "fts5"
}

// Restrict every connection in both pools to this scenario's private schema.
// A test never resets the database or touches another scenario's tables.
func postgresFixture(test testing.TB, dsn string) string {
	test.Helper()
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		test.Fatal("WIKI_TEST_DATABASE_URL must be a PostgreSQL URL")
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = admin.Close() })
	schema := "wiki_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.ExecContext(test.Context(), "CREATE SCHEMA "+schema); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			test.Error(err)
		}
	})
	params := u.Query()
	params.Set("search_path", schema)
	u.RawQuery = params.Encode()
	return u.String()
}

func migratePostgres(test testing.TB, conn *sql.DB) {
	test.Helper()
	files, err := filepath.Glob("../../out/wiki/internal/data/sql/postgres/migrations/*.sql")
	if err != nil || len(files) == 0 {
		test.Fatalf("PostgreSQL migrations unavailable: %v", err)
	}
	tx, err := conn.BeginTx(test.Context(), nil)
	if err != nil {
		test.Fatal(err)
	}
	defer tx.Rollback()
	for _, file := range files {
		script, err := os.ReadFile(file)
		if err != nil {
			test.Fatal(err)
		}
		if _, err := tx.ExecContext(test.Context(), string(script)); err != nil {
			test.Fatalf("%s: %v", file, err)
		}
	}
	if err := tx.Commit(); err != nil {
		test.Fatal(err)
	}
}

func sqliteFixture(test testing.TB) string {
	test.Helper()
	path := filepath.Join(test.TempDir(), "test.db")
	baseline.Do(func() { baseline.schema, baseline.err = migrateFixture(filepath.Join(test.TempDir(), "schema.db")) })
	if baseline.err != nil {
		test.Fatal(baseline.err)
	}
	if err := os.WriteFile(path, baseline.schema, 0600); err != nil {
		test.Fatal(err)
	}
	return path
}

func newTestData(test testing.TB) *fixture {
	test.Helper()
	driver := "sqlite"
	var path string
	if dsn := os.Getenv("WIKI_TEST_DATABASE_URL"); dsn != "" {
		driver = "pgx"
		path = postgresFixture(test, dsn)
	} else {
		path = sqliteFixture(test)
	}
	observerDSN := path
	if driver == "sqlite" {
		// Match the application pool when a background writer commits during a read.
		observerDSN += "?_pragma=busy_timeout(2000)"
	}
	conn, err := sql.Open(driver, observerDSN)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = conn.Close() })
	if driver == "pgx" {
		migratePostgres(test, conn)
	}
	port, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: driver, Source: path}})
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
	return &fixture{Store: biz.NewState(port), db: &fixtureDB{DB: conn, postgres: driver == "pgx"}, work: biz.Build(d).(*biz.Workspace), deps: d}
}

func TestSQLiteObserverBusyTimeout(t *testing.T) {
	t.Setenv("WIKI_TEST_DATABASE_URL", "")
	f := newTestData(t)
	// Keep both connections checked out to verify the setting on each pool member.
	for i := range 2 {
		conn, err := f.db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { checkCall(t, conn.Close()) })
		var timeout int
		if err := conn.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&timeout); err != nil {
			t.Fatal(err)
		}
		if timeout != 2000 {
			t.Fatalf("observer connection %d busy_timeout = %d ms, want 2000 ms", i, timeout)
		}
	}
}

func (f *fixture) createSpace(ctx context.Context, item *gen.Space) (*gen.Space, error) {
	desc := item.Description
	resp, err := service.NewSpaceService(f.deps.Space, f.work).CreateSpace(ctx, &spacepb.CreateSpaceRequest{
		Space: &spacepb.Space{Slug: item.Slug, Name: item.Name, Description: &desc, RefreshSchedule: item.RefreshSchedule},
	})
	if err != nil {
		return nil, err
	}
	return f.deps.Space.GetSpace(ctx, uuid.MustParse(resp.Id))
}

func (f *fixture) updateSpace(ctx context.Context, item *gen.Space) (*gen.Space, error) {
	desc := item.Description
	resp, err := service.NewSpaceService(f.deps.Space, f.work).UpdateSpace(ctx, &spacepb.UpdateSpaceRequest{
		Space:      &spacepb.Space{Id: item.ID.String(), Slug: item.Slug, Name: item.Name, Description: &desc, RefreshSchedule: item.RefreshSchedule, Version: item.Version},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"*"}},
	})
	if err != nil {
		return nil, err
	}
	return f.deps.Space.GetSpace(ctx, uuid.MustParse(resp.Id))
}

func (f *fixture) deleteSpace(ctx context.Context, id uuid.UUID) error {
	_, err := service.NewSpaceService(f.deps.Space, f.work).DeleteSpace(ctx, &spacepb.DeleteSpaceRequest{Id: id.String()})
	return err
}

func (f *fixture) listSpaces(ctx context.Context, pageSize int32) ([]*spacepb.Space, error) {
	resp, err := service.NewSpaceService(f.deps.Space, f.work).ListSpaces(ctx, &spacepb.ListSpacesRequest{PageSize: pageSize})
	if err != nil {
		return nil, err
	}
	return resp.Spaces, nil
}

func (f *fixture) createSource(ctx context.Context, item *gen.Source) (*gen.Source, error) {
	resp, err := service.NewSourceService(f.deps.Source, f.work).CreateSource(ctx, &sourcepb.CreateSourceRequest{
		Source: &sourcepb.Source{SpaceId: item.SpaceId, Name: item.Name, SourceType: item.SourceType, Tags: item.Tags, Config: item.Config, SyncCursor: item.SyncCursor},
	})
	if err != nil {
		return nil, err
	}
	return f.deps.Source.GetSource(ctx, uuid.MustParse(resp.Id))
}

func (f *fixture) updateSource(ctx context.Context, item *gen.Source) (*gen.Source, error) {
	resp, err := service.NewSourceService(f.deps.Source, f.work).UpdateSource(ctx, &sourcepb.UpdateSourceRequest{
		Source:     &sourcepb.Source{Id: item.ID.String(), SpaceId: item.SpaceId, Name: item.Name, SourceType: item.SourceType, Tags: item.Tags, Config: item.Config, SyncCursor: item.SyncCursor},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"*"}},
	})
	if err != nil {
		return nil, err
	}
	return f.deps.Source.GetSource(ctx, uuid.MustParse(resp.Id))
}

func (f *fixture) createMetaSchema(ctx context.Context, item *gen.MetaSchema) (*gen.MetaSchema, error) {
	var saved *gen.MetaSchema
	err := f.deps.MetaSchema.(gen.Transaction).InTx(ctx, func(ctx context.Context) error {
		if err := f.work.BeforeCreateMetaSchema(ctx, item); err != nil {
			return err
		}
		var err error
		saved, err = f.deps.MetaSchema.CreateMetaSchema(ctx, item)
		return err
	})
	return saved, err
}

func (f *fixture) updateMetaSchema(ctx context.Context, item *gen.MetaSchema) (*gen.MetaSchema, error) {
	var saved *gen.MetaSchema
	err := f.deps.MetaSchema.(gen.Transaction).InTx(ctx, func(ctx context.Context) error {
		if err := f.work.BeforeUpdateMetaSchema(ctx, item); err != nil {
			return err
		}
		var err error
		saved, err = f.deps.MetaSchema.UpdateMetaSchema(ctx, item)
		return err
	})
	return saved, err
}

func (f *fixture) deleteSource(ctx context.Context, id uuid.UUID) error {
	_, err := service.NewSourceService(f.deps.Source, f.work).DeleteSource(ctx, &sourcepb.DeleteSourceRequest{Id: id.String()})
	return err
}

func (f *fixture) getWikiPage(ctx context.Context, id uuid.UUID) (*gen.WikiPage, error) {
	var item *gen.WikiPage
	err := f.deps.WikiPage.(gen.Transaction).InTx(ctx, func(ctx context.Context) error {
		var err error
		item, err = f.deps.WikiPage.GetWikiPage(ctx, id)
		if err != nil {
			return err
		}
		return f.work.AfterGetWikiPage(ctx, item)
	})
	return item, err
}

func (f *fixture) listWikiPages(ctx context.Context, opts ...gen.ListOption) ([]*gen.WikiPage, error) {
	var items []*gen.WikiPage
	err := f.deps.WikiPage.(gen.Transaction).InTx(ctx, func(ctx context.Context) error {
		listOpts := gen.ListOptions{Limit: 20}
		for _, opt := range opts {
			opt(&listOpts)
		}
		var err error
		ctx, err = f.work.BeforeListWikiPages(ctx, &listOpts)
		if err != nil {
			return err
		}
		items, err = f.deps.WikiPage.ListWikiPages(ctx, func(o *gen.ListOptions) { *o = listOpts })
		if err != nil {
			return err
		}
		return f.work.AfterListWikiPages(ctx, items)
	})
	return items, err
}
