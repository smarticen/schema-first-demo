package integration

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/internal/biz/contracts/retrieval"
)

// Changing metadata is visible before the slowest attachment finishes. The
// same transaction must also prevent a response already in transit from
// regranting access after the administrator removes a root.
func TestKnownChangeWhileDownloading(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	var revision atomic.Int32
	revision.Store(1)
	reached := make(chan struct{})
	done := make(chan struct{})
	release := sync.OnceFunc(func() { close(done) })
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		n := revision.Load()
		switch r.URL.Path {
		case "/wiki/rest/api/content":
			fmt.Fprint(w, `{"start":0,"results":[{"id":"4","title":"手册","version":{"number":1},"body":{"view":{"value":"<p>说明文字</p>"}}}]}`)
		case "/wiki/rest/api/content/4/child/attachment":
			fmt.Fprintf(w, `{"results":[{"id":"5","title":"notes.txt","version":{"number":%d},"_links":{"download":"/download/notes"}}]}`, n)
		case "/wiki/download/notes":
			if n == 2 {
				select {
				case <-reached:
				default:
					close(reached)
				}
				select {
				case <-done:
				case <-r.Context().Done():
					return
				}
			}
			fmt.Fprintf(w, "下载修订 TEXT_475%d", n)
		default:
			t.Errorf("unexpected KMS request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	defer release()
	root := s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
	s.pullCount(root, 2)
	s.decision(q, "certain", "开")
	old := s.remote(root)["attachment:5"]
	if old == nil {
		t.Fatal("missing first attachment")
	}
	s.refresh("succeeded")
	revision.Store(2)
	finished := make(chan error, 1)
	go func() { _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); finished <- err }()
	select {
	case <-reached:
	case err := <-finished:
		t.Fatal("download not started", err)
	case <-time.After(45 * time.Second):
		t.Fatal("waiting for attachment")
	}
	s.decision(q, "pending", "")
	hits := s.query(&retrieval.SearchKnowledgeRequest{Query: "TEXT_4751"})
	if len(hits.RawHits)+len(hits.WikiHits) != 0 {
		t.Fatal("superseded text exposed during download", hits)
	}
	checkCall(t, s.work.DeleteSource(t.Context(), root.ID))
	release()
	if err := <-finished; err == nil {
		t.Fatal("delayed synchronization committed after withdrawal")
	}
	if _, err := s.work.Read(t.Context(), s.space, old.SourceId, ""); err == nil {
		t.Fatal("withdrawn attachment restored")
	}
	s.decision(q, "certain", "开")
}

func TestLossDuringConfirmationRevokesNewDocument(t *testing.T) {
	s := example(t)
	var calls atomic.Int32
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/help/map.xml":
			fmt.Fprint(w, `<urlset><url><loc>/help/page</loc></url></urlset>`)
		case "/help/page":
			if calls.Add(1) == 2 {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, `<title>指南</title><p>授权内容 TEST_2834</p>`)
		default:
			w.WriteHeader(404)
		}
	})
	root := s.connect("help", remote.URL+"/help/", "map.xml")
	if _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
		t.Fatal("interrupted enumeration completed")
	}
	if len(s.remote(root)) != 0 {
		t.Fatal("newly withdrawn file is active")
	}
	result := s.query(&retrieval.SearchKnowledgeRequest{Query: "TEST_2834"})
	if len(result.RawHits)+len(result.WikiHits) != 0 {
		t.Fatal(result)
	}
	var old string
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT source_id FROM connector_items WHERE parent_id=? AND state='withdrawn'", root.ID.String()).Scan(&old))
	s.pullCount(root, 1)
	if s.remote(root)[remote.URL+"/help/page"].SourceId == old {
		t.Fatal("grant was recycled")
	}
	if _, err := s.work.Read(t.Context(), s.space, old, ""); err == nil {
		t.Fatal("revoked snapshot became visible")
	}
}

func TestInventoryGapBeforeFirstPage(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	var phase atomic.Int32
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		switch phase.Load() {
		case 0:
			fmt.Fprint(w, `{"start":0,"results":[]}`)
		case 1:
			w.WriteHeader(503)
		case 2:
			fmt.Fprint(w, `{"start":1,"results":[]}`)
		}
	})
	root := s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
	s.decision(q, "pending", "")
	s.pullCount(root, 0)
	s.decision(q, "certain", "开")
	fail := func(p int32) {
		t.Helper()
		phase.Store(p)
		if _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
			t.Fatal("broken traversal completed")
		}
	}
	fail(1)
	s.decision(q, "certain", "开")
	fail(2)
	s.decision(q, "pending", "")
	fail(1)
	s.decision(q, "pending", "")
	phase.Store(0)
	s.pullCount(root, 0)
	s.decision(q, "certain", "开")
}

func TestProviderOrdinalCannotGoBackwards(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	var phase atomic.Int32
	phase.Store(9)
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wiki/rest/api/content" {
			rev := phase.Load()
			fmt.Fprintf(w, `{"start":0,"results":[{"id":"4","title":"手册","version":{"number":%d},"body":{"view":{"value":"<p>说明 %d</p>"}}}]}`, rev, rev)
			return
		}
		fmt.Fprint(w, `{"results":[]}`)
	})
	root := s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
	s.pullCount(root, 1)
	before := s.remote(root)["page:4"]
	phase.Store(8)
	if _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
		t.Fatal("accepted obsolete response")
	}
	if after := s.remote(root)["page:4"]; after.Version != before.Version || after.SourceId != before.SourceId {
		t.Fatal("rolled back to a prior revision", after)
	}
	s.decision(q, "pending", "")
	phase.Store(10)
	s.pullCount(root, 1)
	s.decision(q, "certain", "开")
}
