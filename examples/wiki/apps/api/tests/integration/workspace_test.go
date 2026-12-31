package integration

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/workers"
)

func newPublisher(test testing.TB) *fixture {
	test.Helper()
	return withPublisher(test, newTestData(test))
}

func withPublisher(test testing.TB, store *fixture) *fixture {
	test.Helper()
	runtime := workers.NewRuntime(store.work)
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
	return store
}

func TestRefreshAndRetry(test *testing.T) {
	ctx := test.Context()
	app := newPublisher(test)
	work, spaces, sources, pages := app.work, app.deps.Space, app.deps.Source, app.deps.WikiPage
	space, err := spaces.CreateSpace(ctx, &domain.Space{Name: "Docs", Slug: "docs"})
	if err != nil {
		test.Fatal(err)
	}
	id := space.ID.String()
	source, err := sources.CreateSource(ctx, &domain.Source{SpaceId: id, Name: "Test", Config: map[string]string{"content": "First"}})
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
	entries, err := pages.ListWikiPages(ctx, aipquery.ListScope("space_id", id))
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

// An audit failure rolls back the whole Wiki transaction, even though a
// separate actor performs the INSERT. A synced raw version survives it.
func TestAuditFailureRollsBackPublication(t *testing.T) {
	app := newPublisher(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	space, err := app.deps.Space.CreateSpace(ctx, &domain.Space{Name: "Docs", Slug: "docs"})
	if err != nil {
		t.Fatal(err)
	}
	id := space.ID.String()
	source, err := app.deps.Source.CreateSource(ctx, &domain.Source{SpaceId: id, Name: "Test", Config: map[string]string{"content": "One"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.rejectWrite(ctx, "reject_publish", "INSERT", "audit_log", "TRUE", "audit offline"); err != nil {
		t.Fatal(err)
	}
	run, err := app.work.Refresh(ctx, id, false, nil)
	if err != nil || run.State != "failed" || run.Changed != 0 {
		t.Fatal(run, err)
	}
	pages, err := app.deps.WikiPage.ListWikiPages(ctx, aipquery.ListScope("space_id", id))
	if err != nil || len(pages) != 0 {
		t.Fatal(pages, err)
	}
	persisted, err := app.deps.Source.GetSource(ctx, source.ID)
	if err != nil || persisted.SyncCursor == "" {
		t.Fatal("raw channel was rolled back", persisted, err)
	}
	snap, err := app.Read(ctx, id, source.ID.String(), persisted.SyncCursor)
	if err != nil || snap.Content != "One" {
		t.Fatal("raw snapshot lost", err)
	}
	var changes int
	checkCall(t, app.db.QueryRowContext(ctx, `SELECT
        (SELECT count(*) FROM publications)+(SELECT count(*) FROM entry_evidence)+
        (SELECT count(*) FROM page_links)+(SELECT count(*) FROM page_changes)`).Scan(&changes))
	if changes != 0 {
		t.Fatal("partial Wiki transaction", changes)
	}
	if err = app.dropTrigger(ctx, "reject_publish", "audit_log"); err != nil {
		t.Fatal(err)
	}
	run, err = app.work.Refresh(ctx, id, false, nil)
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
		space, err := app.deps.Space.CreateSpace(ctx, &domain.Space{Name: slug, Slug: slug})
		if err != nil {
			t.Fatal(err)
		}
		spaces[i] = space.ID.String()
	}
	var wg sync.WaitGroup
	for _, id := range spaces {
		wg.Go(func() {
			run, err := app.work.Refresh(ctx, id, false, nil)
			if err != nil || run.Space != id || run.State != "succeeded" {
				t.Errorf("space %s received %+v: %v", id, run, err)
			}
		})
	}
	wg.Wait()
	// Accepted jobs outlive the submitter. Inspect the committed publication
	// independently, even when the admission deadline expired during execution.
	auditCtx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	var count int
	err := app.db.QueryRowContext(auditCtx, "SELECT count(DISTINCT space_id) FROM audit_log WHERE action='publish'").Scan(&count)
	if err != nil || count != len(spaces) {
		t.Fatal(count, err)
	}
	// An audit event alone does not prove that the terminal receipt was
	// persisted or that the next job can acquire the space.
	err = app.db.QueryRowContext(auditCtx, `SELECT count(DISTINCT r.space_id)
		FROM refresh_runs r JOIN publication_fences f ON f.space_id = r.space_id
		WHERE r.state = 'succeeded' AND r.publication_count = 1 AND f.active_run = ''`).Scan(&count)
	if err != nil || count != len(spaces) {
		t.Fatal("missing completed receipts or unreleased fences", count, err)
	}
}
