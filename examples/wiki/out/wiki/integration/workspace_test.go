package integration

import (
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/data"
	"testing"
)

func TestRefreshAndRetry(test *testing.T) {
	ctx := test.Context()
	store := newTestData(test)
	events := biz.NewEventBus()
	audit := biz.NewAuditUsecase(events)
	spaces := biz.NewSpaceUsecase(data.NewSpaceRepo(store.port), store, events, audit)
	sources := biz.NewSourceUsecase(data.NewSourceRepo(store.port), events, spaces)
	pages := biz.NewWikiPageUsecase(data.NewWikiPageRepo(store.port), events, spaces)
	schemas := biz.NewMetaSchemaUsecase(data.NewMetaSchemaRepo(store.port), events, spaces)
	work := biz.NewWorkspace(store, spaces, sources, pages, schemas, biz.NewCompilerUsecase(events, audit), audit)
	space, err := spaces.CreateSpace(ctx, &biz.Space{Name: "Docs", Slug: "docs"})
	if err != nil {
		test.Fatal(err)
	}
	id := space.ID.String()
	source, err := sources.CreateSource(ctx, &biz.Source{SpaceId: id, Name: "Test", Config: map[string]string{"content": "First"}})
	if err != nil {
		test.Fatal(err)
	}
	run, err := work.Refresh(ctx, id, false, nil)
	if err != nil || run.Changed != 1 {
		test.Fatal(run, err)
	}
	source.Config["content"] = ""
	if _, err = sources.UpdateSource(ctx, source); err != nil {
		test.Fatal(err)
	}
	run, err = work.Refresh(ctx, id, false, nil)
	if err != nil || run.State != "failed" {
		test.Fatal(run, err)
	}
	entries, err := pages.ListWikiPages(ctx, biz.ListScope("space_id", id))
	if err != nil || len(entries) != 1 || entries[0].MarkdownBody != "First" {
		test.Fatal(entries, err)
	}
	source.Config["content"] = "Second"
	if _, err = sources.UpdateSource(ctx, source); err != nil {
		test.Fatal(err)
	}
	retry, count, err := work.Retry(ctx, run.ID)
	if err != nil || retry.Changed != 1 || count != 1 {
		test.Fatal(retry, count, err)
	}
}
