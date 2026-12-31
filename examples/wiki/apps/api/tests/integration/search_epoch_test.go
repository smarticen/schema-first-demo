package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/internal/domain"
)

func TestBackgroundIndexDrainsBacklogAfterRetry(t *testing.T) {
	const model, chunks = "background-catchup", 41
	var calls atomic.Int32
	encode := liteRTStub(model, func(context.Context, string, int) []float64 { return []float64{1, 0} })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		encode(w, r)
	}))
	t.Cleanup(server.Close)
	t.Setenv("WIKI_EMBED_URL", server.URL+"/v1/embeddings")
	t.Setenv("WIKI_EMBED_MODEL", model)

	// Commit more than one 32-row fill before the worker's first poll.
	f := newTestData(t)
	space, err := f.deps.Space.CreateSpace(t.Context(), &domain.Space{Name: "Backlog", Slug: "backlog"})
	checkCall(t, err)
	s := scenario{t, f, space.ID.String()}
	doc := s.source("待索引原件", strings.Repeat("段落\n\n", chunks), nil, nil)
	_, _, err = s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)

	// Vector writes advance the search epoch. Observe committed progress
	// through the second pool without a foreground query or source update.
	progress := func() int {
		t.Helper()
		var total, stored int
		err := s.db.QueryRowContext(t.Context(), `SELECT count(*), count(e.chunk_id)
			FROM indexable_chunks c LEFT JOIN search_embeddings e
			ON e.chunk_id=c.id AND e.model=? AND length(e.embedding)>0
			WHERE c.space_id=?`, indexModelPrefix+model, s.space).Scan(&total, &stored)
		checkCall(t, err)
		if total != chunks {
			t.Fatalf("indexable chunks = %d, want %d", total, chunks)
		}
		return stored
	}
	if stored := progress(); stored != 0 {
		t.Fatalf("found %d vectors before startup", stored)
	}
	withPublisher(t, f)
	deadline := time.After(10 * time.Second)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for stored := progress(); stored != chunks; stored = progress() {
		select {
		case <-deadline:
			t.Fatalf("background index stalled at %d/%d vectors after %d calls", stored, chunks, calls.Load())
		case <-ticker.C:
		}
	}
}
