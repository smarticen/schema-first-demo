package integration

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"example.com/wiki/app/internal/biz"
	gen "example.com/wiki/internal/biz"
	refresh "example.com/wiki/internal/biz/contracts/refresh"
)

func (s scenario) runHistory() []*refresh.RefreshRun {
	s.Helper()
	runs, err := s.work.ListRefreshRuns(s.Context(), &refresh.ListRefreshRunsRequest{SpaceId: s.space})
	checkCall(s.T, err)
	return runs.Runs
}

func (s scenario) waitFinished(id string) *refresh.RefreshRun {
	s.Helper()
	ctx, cancel := context.WithTimeout(s.Context(), 90*time.Second)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		for _, run := range s.runHistory() {
			if run.Id == id && run.State != "running" {
				return run
			}
		}
		select {
		case <-ctx.Done():
			s.Fatal("refresh did not settle", id)
		case <-tick.C:
		}
	}
}

func TestRefreshBackgroundReceipt(t *testing.T) {
	s := example(t)
	reached, resume := make(chan struct{}), make(chan struct{})
	var first sync.Once
	service := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		first.Do(func() { close(reached) })
		select {
		case <-resume:
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-r.Context().Done():
		}
	})
	unblock := sync.OnceFunc(func() { close(resume) })
	defer unblock()
	root := s.connect("help", service.URL, "/")
	request, cancel := context.WithCancel(t.Context())
	defer cancel()
	reply, err := s.work.TriggerRefresh(request, &refresh.TriggerRefreshRequest{SpaceId: s.space, Background: true})
	checkCall(t, err)
	cancel()
	if reply.State != "running" || reply.RunId == "" {
		t.Fatal("no start receipt", reply)
	}
	select {
	case <-reached:
	case <-time.After(45 * time.Second):
		t.Fatal("connector did not receive the request")
	}
	history := s.runHistory()
	if len(history) != 1 || history[0].State != "running" || history[0].Id != reply.RunId ||
		history[0].FinishedAt != nil || history[0].Phase != "sync" || len(history[0].Sources) != 1 ||
		history[0].Sources[0].SourceId != root.ID.String() || history[0].Sources[0].State != "running" {
		t.Fatalf("incomplete receipt %+v", history)
	}
	unblock()
	done := s.waitFinished(reply.RunId)
	if done.State != "partial" || done.Unchanged || done.FailedCount != 1 || done.FinishedAt == nil ||
		len(done.Sources) != 1 || done.Sources[0].State != "failed" {
		t.Fatalf("incorrect settlement %+v", done)
	}
	retry, err := s.work.RetryFailedItems(t.Context(), &refresh.RetryFailedItemsRequest{RunId: done.Id, Background: true})
	checkCall(t, err)
	if retry.QueuedCount != 1 || retry.RunId == done.Id || s.waitFinished(retry.RunId).State != "partial" {
		t.Fatal(retry)
	}
}

func TestRefreshCheckpointAndWithdrawal(t *testing.T) {
	s := example(t)
	model := s.schema(&gen.MetaSchema{Title: "指南", SchemaKey: "guide"})
	s.source("入门", "第一行", model, nil)
	s.refresh("succeeded")
	s.refresh("succeeded")
	items := s.runHistory()
	if len(items) != 2 || !items[0].Unchanged || items[0].PublicationCount != 0 || items[1].Unchanged ||
		items[1].PublicationCount != 1 || items[1].ChangedCount != 1 {
		t.Fatalf("unclear no-op %+v", items)
	}
	checkCall(t, s.retire(model, "archive", ""))
	before := s.generation()
	checkCall(t, s.exec(t.Context(), `CREATE TRIGGER offline_progress BEFORE UPDATE OF publication_count ON refresh_runs
	    WHEN NEW.publication_count > OLD.publication_count BEGIN SELECT RAISE(ABORT,'checkpoint unavailable'); END`))
	rolled := s.refresh("failed")
	if rolled.Changed != 0 || rolled.Withdrawn != 0 || rolled.Publications != 0 || s.generation() != before || len(s.pages()) != 1 {
		t.Fatalf("rejected progress leaked into publication %+v", rolled)
	}
	checkCall(t, s.exec(t.Context(), "DROP TRIGGER offline_progress"))
	retry := s.refresh("succeeded")
	inHistory := s.runHistory()[0]
	if retry.Withdrawn != 1 || retry.Changed != 1 || retry.Publications != 1 || inHistory.WithdrawnCount != 1 ||
		inHistory.PublicationCount != 1 || inHistory.ChangedCount != 1 || inHistory.Unchanged {
		t.Fatalf("missing retractions %+v %+v", retry, inHistory)
	}
	again, err := s.work.Refresh(t.Context(), s.space, true, nil)
	checkCall(t, err)
	if again.State != "succeeded" || again.Withdrawn != 0 || s.runHistory()[0].WithdrawnCount != 0 {
		t.Fatal("already archived pages were counted twice", again)
	}
	// An out-of-order finalizer must leave the saved receipt unchanged.
	retry.State = "failed"
	if err := s.Record(t.Context(), retry, []string{"*"}); err == nil || s.runHistory()[1].State != "succeeded" {
		t.Fatal("settled run was overwritten")
	}
}

func TestRefreshRecoversInterruptedRuns(t *testing.T) {
	ctx := t.Context()
	f := newTestData(t)
	var spaces []string
	for i := range 2 {
		name := fmt.Sprintf("restart-%d", i)
		space, err := f.deps.Space.CreateSpace(ctx, &gen.Space{Name: name, Slug: name})
		checkCall(t, err)
		id := space.ID.String()
		spaces = append(spaces, id)
		start := biz.Run{ID: name, Space: id, Started: time.Now(), Phase: "compile", State: "running"}
		checkCall(t, f.Record(ctx, start, nil))
		_, err = f.db.ExecContext(ctx, "UPDATE publication_fences SET active_run=? WHERE space_id=?", name, id)
		checkCall(t, err)
		_, err = f.db.ExecContext(ctx, `UPDATE refresh_runs SET publication_count=?,changed_count=?,withdrawn_count=?,
			source_results='[{"source":"lost","state":"running"}]' WHERE id=?`, i, 12*i, 2*i, name)
		checkCall(t, err)
	}
	withPublisher(t, f)
	for i, id := range spaces {
		s := scenario{t, f, id}
		history := s.runHistory()
		state := []string{"failed", "partial"}[i]
		if len(history) != 1 || history[0].State != state || history[0].ChangedCount != int32(i*12) || history[0].WithdrawnCount != int32(i*2) ||
			history[0].PublicationCount != int32(i) || history[0].FailedCount != 1 || history[0].Unchanged ||
			history[0].FinishedAt == nil || history[0].Sources[0].State != "interrupted" {
			t.Fatalf("recovery %+v", history)
		}
		var active string
		checkCall(t, f.db.QueryRowContext(ctx, "SELECT active_run FROM publication_fences WHERE space_id=?", id).Scan(&active))
		if active != "" {
			t.Fatal("stranded publication fence", active)
		}
		// Repeating startup reconciliation has no effect on a terminal row.
		second := biz.Build(f.deps).(*biz.Workspace)
		rt := gen.NewArchRuntime(second)
		checkCall(t, rt.Stop(ctx))
		if s.runHistory()[0].FailedCount != 1 {
			t.Fatal("recovery duplicated retry obligation")
		}
		next, n, err := f.work.Retry(ctx, history[0].Id)
		checkCall(t, err)
		if n != 1 || next.ID == history[0].Id || next.State != "succeeded" {
			t.Fatal(next, n)
		}
	}
}

func TestRefreshStartIsAtomic(t *testing.T) {
	s := example(t)
	checkCall(t, s.exec(t.Context(), `CREATE TRIGGER hold_run BEFORE UPDATE OF active_run ON publication_fences
	  WHEN NEW.active_run <> '' BEGIN SELECT RAISE(ABORT,'fence unavailable'); END`))
	_, err := s.work.TriggerRefresh(t.Context(), &refresh.TriggerRefreshRequest{SpaceId: s.space, Background: true})
	if err == nil || len(s.runHistory()) != 0 {
		t.Fatalf("orphaned start %+v", err)
	}
	checkCall(t, s.exec(t.Context(), "DROP TRIGGER hold_run"))
	s.refresh("succeeded")
}

func TestRefreshOneDurableSuccessor(t *testing.T) {
	s := example(t)
	active, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	server := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		first.Do(func() {
			close(active)
			select {
			case <-release:
			case <-r.Context().Done():
			}
		})
		_, _ = fmt.Fprint(w, "<title>说明</title><p>本次内容</p>")
	})
	goAhead := sync.OnceFunc(func() { close(release) })
	defer goAhead()
	s.connect("help", server.URL, "/")
	submit := func(full bool) string {
		reply, err := s.work.TriggerRefresh(t.Context(), &refresh.TriggerRefreshRequest{SpaceId: s.space, Background: true, FullRebuild: full})
		checkCall(t, err)
		if reply.State != "running" {
			t.Fatal(reply)
		}
		return reply.RunId
	}
	start := submit(false)
	select {
	case <-active:
	case <-time.After(time.Minute):
		t.Fatal("worker never started")
	}
	follow := submit(false)
	if follow == start || submit(true) != follow || submit(false) != follow {
		t.Fatal("coalesced requests did not share a distinct durable receipt")
	}
	runs := s.runHistory()
	if len(runs) != 2 || runs[0].Id != follow || runs[0].Phase != "queued" || runs[1].Phase != "sync" {
		t.Fatalf("queue %+v", runs)
	}
	goAhead()
	if done := s.waitFinished(follow); done.State != "succeeded" || done.PublicationCount != 1 || done.Unchanged {
		t.Fatalf("full rebuild lost %+v", done)
	}
	if len(s.runHistory()) != 2 {
		t.Fatal("duplicate successor")
	}
}

func TestRefreshFailedReceiptWriteRetainsCommit(t *testing.T) {
	s := example(t)
	s.source("说明", "第一批", nil, nil)
	checkCall(t, s.exec(t.Context(), `CREATE TRIGGER fail_finish BEFORE INSERT ON refresh_runs
		WHEN NEW.state='succeeded' BEGIN SELECT RAISE(ABORT,'finish unavailable'); END`))
	before := s.generation()
	_, err := s.work.Refresh(t.Context(), s.space, false, nil)
	if err == nil {
		t.Fatal("expected failed receipt write")
	}
	history := s.runHistory()
	if len(history) != 1 || history[0].State != "partial" || history[0].PublicationCount != 1 ||
		history[0].ChangedCount != 1 || s.generation() != before+1 || history[0].FailedCount != 1 {
		t.Fatalf("lost recovery checkpoint %+v", history)
	}
	checkCall(t, s.exec(t.Context(), "DROP TRIGGER fail_finish"))
	s.refresh("succeeded")
}
