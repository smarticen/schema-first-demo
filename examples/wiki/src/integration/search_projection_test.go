package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func projectionFixture(t *testing.T, endpoint, model string) (scenario, *pgx.Conn) {
	t.Helper()
	dsn := os.Getenv("WIKI_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set WIKI_TEST_PG_DSN to a migrated PostgreSQL test database")
	}
	t.Setenv("WIKI_PG_DSN", dsn)
	t.Setenv("WIKI_PG_QUERY_TIMEOUT", "30s")
	t.Setenv("WIKI_EMBED_URL", endpoint)
	t.Setenv("WIKI_EMBED_MODEL", model)
	// Parse the same pool options as production. The independent observer
	// needs only the connection settings, not the pool-specific parameters.
	config, err := pgxpool.ParseConfig(dsn)
	checkCall(t, err)
	pg, err := pgx.ConnectConfig(t.Context(), config.ConnConfig)
	checkCall(t, err)
	var space string
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := pg.Close(ctx); err != nil {
			t.Error(err)
		}
		if space == "" {
			return
		}
		// A canceled wait can close pgx's observer. Remove only the
		// fixture's own projection, using an independent connection.
		cleanup, err := pgx.ConnectConfig(ctx, config.ConnConfig)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := cleanup.Exec(ctx, `DELETE FROM wiki_search.heads WHERE space_id=$1`, space); err != nil {
			t.Error(err)
		}
		if err := cleanup.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	s := example(t)
	space = s.space
	return s, pg
}

// Do not issue a search to kick off the projection. Verify that the
// background index actually starts from a committed raw source change.
func waitForProjection(s scenario, pg *pgx.Conn, count int) {
	s.Helper()
	ctx, cancel := context.WithTimeout(s.Context(), 4*time.Minute)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var observed int
	for {
		var token string
		checkCall(s.T, s.One(ctx, gen.QueryIndexEpoch, s.space).Scan(&token))
		err := pg.QueryRow(ctx, `SELECT count(f.embedding) FROM wiki_search.heads h
            LEFT JOIN wiki_search.fragments f ON f.space_id=h.space_id
            WHERE h.space_id=$1 AND h.snapshot=$2 GROUP BY h.space_id`, s.space, token).Scan(&observed)
		if err == nil && observed == count {
			return
		}
		if err != nil && err != pgx.ErrNoRows {
			s.Fatal(err)
		}
		select {
		case <-ctx.Done():
			s.Fatalf("projected vectors %d, want %d, last error %v", observed, count, err)
		case <-ticker.C:
		}
	}
}

func TestPostgresSearchLifecycle(t *testing.T) {
	var calls atomic.Int32
	encoder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Inputs []struct{ Text string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		var vectors [][]float64
		for _, input := range req.Inputs {
			if strings.Contains(input.Text, "原件 ERR_PARAM_ARRAY_01") || input.Text == "semantic-only" {
				vectors = append(vectors, []float64{1, 0})
			} else {
				vectors = append(vectors, []float64{0, 1})
			}
			calls.Add(1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": vectors})
	}))
	defer encoder.Close()
	s, pg := projectionFixture(t, encoder.URL, "test-snapshot-model")
	doc := s.source("打开报表", "原件 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	waitForProjection(s, pg, 1)
	q := &retrieve.SearchKnowledgeRequest{Query: "semantic-only"}
	hit := s.query(q)
	if len(hit.RawHits) != 1 || hit.RawHits[0].SourceId != doc.ID.String() || !strings.Contains(hit.RetrievalMode, "postgresql") ||
		!strings.Contains(hit.RetrievalMode, "pgvector") || calls.Load() != 2 {
		t.Fatalf("wrong projection mode %s, calls %d, hits %v", hit.RetrievalMode, calls.Load(), hit.RawHits)
	}
	// This query vector is orthogonal to the source, so only the PG
	// lexical path and its current local identifier check can recover it.
	exact := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
	if len(exact.RawHits) != 1 || exact.RawHits[0].SourceId != doc.ID.String() || !strings.Contains(exact.RetrievalMode, "postgresql") {
		t.Fatal("missing PG identifier", exact)
	}
	doc.Config["content"] = "新的示例"
	s.saveAndSync(doc)
	if got := s.query(q); len(got.RawHits) != 0 {
		t.Fatal("old vector survived a source revision", got)
	}
	current := s.query(&retrieve.SearchKnowledgeRequest{Query: "新的示例"})
	if len(current.RawHits) != 1 || current.RawHits[0].Snippet != "新的示例" {
		t.Fatal(current)
	}
	checkCall(t, s.work.DeleteSource(s.Context(), doc.ID))
	if got := s.query(&retrieve.SearchKnowledgeRequest{Query: "新的示例"}); len(got.RawHits) != 0 {
		t.Fatal("deleted source", got)
	}
	waitForProjection(s, pg, 0)
	// Exercise teardown after losing the observer, as on a canceled poll.
	checkCall(t, pg.Close(t.Context()))
}

func TestProjectionOfflineUsesCurrentLocalTerms(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "invalid connection string")
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	s := example(t)
	doc := s.source("操作", "复选框 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	hit := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
	if len(hit.RawHits) != 1 || !strings.Contains(hit.RetrievalMode, "fts5+pg-offline") {
		t.Fatal(hit)
	}
}

func TestProjectionOfflineEncoder(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	s := example(t)
	doc := s.source("操作", "原文 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/invalid" {
			_, _ = w.Write([]byte(`{"vectors":[[0,0]]}`))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	for _, config := range []struct{ endpoint, model string }{
		{"", "unconfigured"}, {server.URL, ""}, {server.URL, "unavailable"}, {server.URL + "/invalid", "invalid"},
	} {
		t.Setenv("WIKI_EMBED_URL", config.endpoint)
		t.Setenv("WIKI_EMBED_MODEL", config.model)
		hit := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
		if hit.RetrievalMode != "fts5+encoder-offline" || len(hit.RawHits) != 1 || hit.RawHits[0].SourceId != doc.ID.String() {
			t.Fatalf("expected an explicit lexical fallback for %q, got %v", config.model, hit)
		}
	}
}

// Distinguish the two documents only by visuals. The query text and the
// snippets have no terms in common. No query bytes become a source or row.
func TestPostgresNativeCLIP(t *testing.T) {
	endpoint := os.Getenv("WIKI_TEST_CLIP_URL")
	if endpoint == "" {
		t.Skip("set WIKI_TEST_CLIP_URL to the reference encoder")
	}
	model := os.Getenv("WIKI_TEST_CLIP_MODEL")
	if model == "" {
		model = "cn-clip-b16-v1-1e714f39979de72da95299fb"
	}
	// A CPU reference model can be much slower on a shared integration host.
	t.Setenv("WIKI_EMBED_QUERY_TIMEOUT", "90s")
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "3m")
	s, pg := projectionFixture(t, endpoint, model)
	var ids []string
	for _, asset := range []string{shapeData(t, false), movingSquare(t)} {
		doc := s.source("示例", "图案", nil, map[string]string{"asset": asset})
		_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
		checkCall(t, err)
		ids = append(ids, doc.ID.String())
		waitForProjection(s, pg, len(ids))
	}
	for _, probe := range []struct {
		text, picture string
		first         int
	}{
		{"蓝色圆形", "", 0}, {"红色正方形", "", 1},
		{"", shapeData(t, false), 0}, {"红色方块 red square", shapeData(t, true), 1},
	} {
		hit := s.query(&retrieve.SearchKnowledgeRequest{Query: probe.text, ImageData: probe.picture})
		if len(hit.RawHits) == 0 || hit.RawHits[0].SourceId != ids[probe.first] || len(hit.RawHits[0].AssetIds) != 1 ||
			!strings.Contains(hit.RetrievalMode, "pgvector") {
			t.Fatalf("native query %q, mode %q, hits %v", probe.text, hit.RetrievalMode, hit.RawHits)
		}
		first := hit.RawHits[0]
		asset := hit.ResolvedAssets[first.SourceId+"@"+first.Version]
		if asset == nil || asset.Anchor != "p1" || asset.IsAnimated != (probe.first == 1) {
			t.Fatalf("missing original media for query %q: %v", probe.text, asset)
		}
	}
	var count int
	checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM search_chunks WHERE space_id=?`, s.space).Scan(&count))
	if count != 2 {
		t.Fatalf("query data leaked into the index: %d", count)
	}
}

func shapeFrame(red bool, shift int) *image.Paletted {
	palette := color.Palette{color.White, color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	img := image.NewPaletted(image.Rect(0, 0, 224, 224), palette)
	for y := range 224 {
		for x := range 224 {
			switch {
			case red && x >= 20+shift && x <= 204+shift && y >= 20 && y <= 204:
				img.SetColorIndex(x, y, 1)
			case !red && (x-112)*(x-112)+(y-112)*(y-112) <= 92*92:
				img.SetColorIndex(x, y, 2)
			}
		}
	}
	return img
}

func shapeData(t *testing.T, red bool) string {
	t.Helper()
	var raw bytes.Buffer
	checkCall(t, png.Encode(&raw, shapeFrame(red, 0)))
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw.Bytes())
}

func movingSquare(t *testing.T) string {
	t.Helper()
	var raw bytes.Buffer
	animation := gif.GIF{Delay: []int{10, 10}, Image: []*image.Paletted{shapeFrame(true, 0), shapeFrame(true, -6)}}
	checkCall(t, gif.EncodeAll(&raw, &animation))
	return "data:image/gif;base64," + base64.StdEncoding.EncodeToString(raw.Bytes())
}

// Pause after the encoder receives committed data. Withdrawal must commit
// without waiting for the HTTP response. The late result cannot be written
// into a newer cut, even if its numeric chunk identifier was reused.
func TestWithdrawalDuringEncoding(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	doc := s.source("指南", "即将撤回的原件", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	received, release := make(chan struct{}), make(chan struct{})
	var pause, resume sync.Once
	encoder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data struct{ Inputs []struct{ Text string } }
		if json.NewDecoder(r.Body).Decode(&data) != nil || len(data.Inputs) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.Contains(data.Inputs[0].Text, "即将撤回的原件") {
			pause.Do(func() { close(received) })
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = w.Write([]byte(`{"vectors":[[1,0]]}`))
	}))
	defer encoder.Close()
	unblock := func() { resume.Do(func() { close(release) }) }
	defer unblock()
	t.Setenv("WIKI_EMBED_URL", encoder.URL)
	t.Setenv("WIKI_EMBED_MODEL", "withdrawal-test")
	type outcome struct {
		response *retrieve.SearchKnowledgeResponse
		err      error
	}
	done := make(chan outcome, 1)
	go func() {
		reply, err := s.work.SearchKnowledge(ctx, &retrieve.SearchKnowledgeRequest{SpaceId: s.space, Query: "语义检索"})
		done <- outcome{reply, err}
	}()
	select {
	case <-received:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case early := <-done:
		t.Fatalf("query skipped the indexed source: %v, %v", early.response, early.err)
	}
	checkCall(t, s.work.DeleteSource(ctx, doc.ID))
	unblock()
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case result := <-done:
		checkCall(t, result.err)
		if len(result.response.RawHits)+len(result.response.WikiHits)+len(result.response.ResolvedSources) != 0 {
			t.Fatal("withdrawn content was delivered", result.response)
		}
	}
	var count int
	checkCall(t, s.db.QueryRowContext(ctx, `SELECT count(*) FROM search_embeddings WHERE model='withdrawal-test'`).Scan(&count))
	if count != 0 {
		t.Fatal("late embedding survived withdrawal")
	}
}

func TestWithdrawalOfQueryAsset(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	media, _ := testAnimation(t)
	doc := s.source("查询截图", "原始媒体", nil, map[string]string{"asset": media})
	_, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)
	// Revoke the source after the caller obtained the asset and before
	// any retrieval score can be used. No SQLite transaction spans this call.
	revoked := make(chan error, 1)
	var once sync.Once
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { revoked <- s.work.DeleteSource(r.Context(), doc.ID) })
		_, _ = w.Write([]byte(`{"vectors":[[1,0]]}`))
	}))
	defer endpoint.Close()
	t.Setenv("WIKI_EMBED_URL", endpoint.URL)
	t.Setenv("WIKI_EMBED_MODEL", "asset-withdrawal")
	_, err = s.work.SearchKnowledge(t.Context(), &retrieve.SearchKnowledgeRequest{
		SpaceId: s.space, ImageAssetId: doc.ID.String(),
	})
	select {
	case deleted := <-revoked:
		checkCall(t, deleted)
	default:
		t.Fatal("asset was not resolved before the model request")
	}
	if err == nil {
		t.Fatal("late scores accepted a revoked image as input")
	}
}
