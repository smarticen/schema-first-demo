package integration

import (
	"context"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/data"
	"fmt"
	"sync"
	"testing"
	"time"
)

type publisher struct {
	*biz.Workspace
	*fixture
	spaces  *biz.SpaceUsecase
	sources *biz.SourceUsecase
	pages   *biz.WikiPageUsecase
}

func newPublisher(test *testing.T) publisher {
	test.Helper()
	store := newTestData(test)
	events := biz.NewEventBus()
	audit := biz.NewAuditUsecase(events)
	spaces := biz.NewSpaceUsecase(data.NewSpaceRepo(store.port), store, events, audit)
	sources := biz.NewSourceUsecase(data.NewSourceRepo(store.port), events, spaces)
	pages := biz.NewWikiPageUsecase(data.NewWikiPageRepo(store.port), events, spaces)
	schemas := biz.NewMetaSchemaUsecase(data.NewMetaSchemaRepo(store.port), events, spaces)
	work := biz.NewWorkspace(store, spaces, sources, pages, schemas, biz.NewCompilerUsecase(events, audit), audit)

	runtime := biz.NewArchRuntime(biz.NewApplication(work, nil))
	exited := make(chan error, 1)
	go func() { exited <- runtime.Start(context.Background()) }()
	test.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := runtime.Stop(ctx); err != nil {
			test.Error(err)
		}
		select {
		case err := <-exited:
			if err != nil {
				test.Error(err)
			}
		case <-ctx.Done():
			test.Error("runtime did not stop")
		}
	})
	return publisher{work, store, spaces, sources, pages}
}

func TestRefreshAndRetry(test *testing.T) {
	ctx := test.Context()
	app := newPublisher(test)
	work, spaces, sources, pages := app.Workspace, app.spaces, app.sources, app.pages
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

// An audit failure must roll back snapshots, page writes and the cursor in the
// very same transaction, even though a separate actor performs the INSERT.
func TestAuditFailureRollsBackPublication(t *testing.T) {
	app := newPublisher(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	space, err := app.spaces.CreateSpace(ctx, &biz.Space{Name: "Docs", Slug: "docs"})
	if err != nil {
		t.Fatal(err)
	}
	id := space.ID.String()
	source, err := app.sources.CreateSource(ctx, &biz.Source{SpaceId: id, Name: "Test", Config: map[string]string{"content": "One"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.exec(ctx, "CREATE TRIGGER reject_publish BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT,'audit offline'); END"); err != nil {
		t.Fatal(err)
	}
	run, err := app.Refresh(ctx, id, false, nil)
	if err != nil || run.State != "failed" || run.Changed != 0 {
		t.Fatal(run, err)
	}
	pages, err := app.pages.ListWikiPages(ctx, biz.ListScope("space_id", id))
	if err != nil || len(pages) != 0 {
		t.Fatal(pages, err)
	}
	persisted, err := app.sources.GetSource(ctx, source.ID)
	if err != nil || persisted.SyncCursor != "" {
		t.Fatal(persisted, err)
	}
	if err = app.exec(ctx, "DROP TRIGGER reject_publish"); err != nil {
		t.Fatal(err)
	}
	run, err = app.Refresh(ctx, id, false, nil)
	if err != nil || run.Changed != 1 || run.State != "succeeded" {
		t.Fatal(run, err)
	}
	var target string
	if err = app.db.QueryRowContext(ctx, "SELECT target_id FROM audit_log WHERE space_id=? AND action='publish'", id).Scan(&target); err != nil || target != run.ID {
		t.Fatal(target, err)
	}
}

func TestConcurrentSpacesReceiveTheirOwnPublication(t *testing.T) {
	app := newPublisher(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	spaces := make([]string, 16)
	for i := range spaces {
		slug := fmt.Sprintf("space-%d", i)
		space, err := app.spaces.CreateSpace(ctx, &biz.Space{Name: slug, Slug: slug})
		if err != nil {
			t.Fatal(err)
		}
		spaces[i] = space.ID.String()
	}
	var wg sync.WaitGroup
	for _, id := range spaces {
		wg.Go(func() {
			run, err := app.Refresh(ctx, id, false, nil)
			if err != nil || run.Space != id || run.State != "succeeded" {
				t.Errorf("space %s received %+v: %v", id, run, err)
			}
		})
	}
	wg.Wait()
	var count int
	err := app.db.QueryRowContext(ctx, "SELECT count(DISTINCT space_id) FROM audit_log WHERE action='publish'").Scan(&count)
	if err != nil || count != len(spaces) {
		t.Fatal(count, err)
	}
}
