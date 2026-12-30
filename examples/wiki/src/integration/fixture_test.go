package integration

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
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
