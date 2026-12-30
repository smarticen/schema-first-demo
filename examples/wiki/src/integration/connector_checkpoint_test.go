package integration

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/app/internal/biz"
)

// The first attachment download stalls before the importer can visit the
// second result on the same page. Its change must already be durable.
func TestPageObservationsSurviveInterruptedDownload(t *testing.T) {
	s := example(t)
	_, _, topic := s.textQuestion()
	q := switchRequest(topic, "R2")
	var phase atomic.Int32
	reached := make(chan struct{})
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		stage := phase.Load()
		switch r.URL.Path {
		case "/wiki/rest/api/content":
			version := 1
			if stage > 0 {
				version = 2
			}
			fmt.Fprintf(w, `{"start":0,"results":[%s,%s]}`, kmsPage(1, 1, "HEAD_301"), kmsPage(2, version, fmt.Sprintf("TAIL_30%d", version)))
		case "/wiki/rest/api/content/1/child/attachment":
			if stage == 0 {
				fmt.Fprint(w, `{"results":[]}`)
				return
			}
			fmt.Fprint(w, `{"results":[{"id":"5","title":"检查.txt","version":{"number":1},"_links":{"download":"/wiki/doc/5"}}]}`)
		case "/wiki/rest/api/content/2/child/attachment":
			fmt.Fprint(w, `{"results":[]}`)
		case "/wiki/doc/5":
			if stage == 1 {
				close(reached)
				<-r.Context().Done()
				return
			}
			fmt.Fprint(w, "FILE_303")
		default:
			w.WriteHeader(404)
		}
	})
	root := s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
	snap, count, err := s.work.Sync(s.Context(), root.ID.String(), false)
	checkCall(t, err)
	if count != 2 {
		t.Fatal(count)
	}
	old := s.remote(root)["page:2"]
	before, err := s.work.Read(s.Context(), s.space, old.SourceId, "")
	checkCall(t, err)
	phase.Store(1)
	ctx, cancel := context.WithCancel(s.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() { _, _, err := s.work.Sync(ctx, root.ID.String(), false); finished <- err }()
	select {
	case <-reached:
	case err := <-finished:
		t.Fatal("early return from download", err)
	case <-time.After(2 * time.Minute):
		t.Fatal("no attachment request")
	}
	var staged int
	checkCall(t, s.db.QueryRowContext(s.Context(), `SELECT count(*) FROM source_obligations
 WHERE source_id=? AND document_id='page:2' AND revision<>?`, root.ID.String(), old.Version).Scan(&staged))
	cancel()
	if err = <-finished; err == nil || staged != 1 {
		t.Fatal("known change was not checkpointed before download", err, staged)
	}
	var cursor string
	checkCall(t, s.db.QueryRowContext(s.Context(), `SELECT sync_cursor FROM sources WHERE id=?`, root.ID.String()).Scan(&cursor))
	if cursor != snap.Cursor {
		t.Fatal("cancellation advanced the successful cursor")
	}
	s.decision(q, "pending", "")
	assertCurrentMirror(s, before, "TAIL_301", false)
	if _, err = s.work.Read(s.Context(), s.space, before.ID, before.Cursor); err != nil {
		t.Fatal("interruption removed authorized history", err)
	}
	phase.Store(2)
	s.pullCount(root, 2)
	s.pullCount(root, 0)
	s.decision(q, "certain", "开")
	assertCurrentMirror(s, biz.Snapshot{ID: before.ID}, "TAIL_302", true)
}
