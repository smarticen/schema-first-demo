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

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

// Keep deployment settings out of the test process. Native tests explicitly
// opt in through WIKI_TEST_LITERT_URL.
func TestMain(m *testing.M) {
	for _, suffix := range []string{"URL", "MODEL", "THRESHOLD", "QUERY_TIMEOUT", "BATCH_TIMEOUT"} {
		if err := os.Unsetenv("WIKI_EMBED_" + suffix); err != nil {
			panic(err)
		}
	}
	m.Run()
}

const indexModelPrefix = "litert-lm/eg2-v1/"

type liteRTPart struct {
	Type, Text string
	Image      struct{ URL string } `json:"image_url"`
}

func liteRTInputText(parts []liteRTPart) (string, bool) {
	if len(parts) == 0 || parts[0].Type != "text" {
		return "", false
	}
	for _, image := range parts[1:] {
		if image.Type != "image_url" || !strings.HasPrefix(image.Image.URL, "data:image/png;base64,") {
			return "", false
		}
	}
	for _, prefix := range []string{"title: none | text: ", "task: search result | query: ", "task: sentence similarity | query: "} {
		if text, ok := strings.CutPrefix(parts[0].Text, prefix); ok {
			return text, true
		}
	}
	return "", false
}

// Keep the real HTTP adapter in the loop, including task prefixes, grouped
// image frames and indexed results. A nil vector simulates an omitted row.
func liteRTStub(model string, encode func(context.Context, string, int) []float64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string
			Format string `json:"encoding_format"`
			Input  [][]liteRTPart
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/embeddings" ||
			json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model || req.Format != "float" || len(req.Input) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var rows []map[string]any
		for i, parts := range req.Input {
			text, ok := liteRTInputText(parts)
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if v := encode(r.Context(), text, len(parts)-1); v != nil {
				rows = append(rows, map[string]any{"index": i, "embedding": v})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": model, "data": rows})
	}
}

func useLiteRTStub(t *testing.T, model string, encode func(context.Context, string, int) []float64) {
	t.Helper()
	server := httptest.NewServer(liteRTStub(model, encode))
	t.Cleanup(server.Close)
	t.Setenv("WIKI_EMBED_URL", server.URL+"/v1/embeddings")
	t.Setenv("WIKI_EMBED_MODEL", model)
}

// Observe committed vectors from a separate connection before any search
// can populate them on demand.
func waitForEmbeddings(s scenario, count int) {
	s.Helper()
	ctx, cancel := context.WithTimeout(s.Context(), 4*time.Minute)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	model := indexModelPrefix + os.Getenv("WIKI_EMBED_MODEL")
	for {
		var observed int
		err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM search_embeddings e
    JOIN search_chunks c ON c.id=e.chunk_id
    WHERE c.space_id=? AND e.model=? AND length(e.embedding)>0`, s.space, model).Scan(&observed)
		if err == nil && observed == count {
			return
		}
		if err != nil && ctx.Err() == nil {
			s.Fatal(err)
		}
		select {
		case <-ctx.Done():
			s.Fatalf("stored vectors %d, want %d: %v", observed, count, ctx.Err())
		case <-ticker.C:
		}
	}
}

func TestSearchLifecycle(t *testing.T) {
	var calls atomic.Int32
	useLiteRTStub(t, "test-snapshot-model", func(_ context.Context, text string, _ int) []float64 {
		calls.Add(1)
		if strings.Contains(text, "原件 ERR_PARAM_ARRAY_01") || text == "semantic-only" {
			return []float64{1, 0}
		}
		return []float64{0, 1}
	})
	s := example(t)
	doc := s.source("打开报表", "原件 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	waitForEmbeddings(s, 1)
	q := &retrieve.SearchKnowledgeRequest{Query: "semantic-only"}
	hit := s.query(q)
	if len(hit.RawHits) != 1 || hit.RawHits[0].SourceId != doc.ID.String() || !strings.Contains(hit.RetrievalMode, s.lexicalMode()) ||
		!strings.Contains(hit.RetrievalMode, "multimodal-rrf") || calls.Load() != 2 {
		t.Fatalf("wrong retrieval mode %s, calls %d, hits %v", hit.RetrievalMode, calls.Load(), hit.RawHits)
	}
	// This query vector is orthogonal to the source, so only the
	// local lexical and identifier paths can recover it.
	exact := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
	if len(exact.RawHits) != 1 || exact.RawHits[0].SourceId != doc.ID.String() || !strings.Contains(exact.RetrievalMode, s.lexicalMode()) {
		t.Fatal("missing local identifier", exact)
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
	checkCall(t, s.deleteSource(s.Context(), doc.ID))
	if got := s.query(&retrieve.SearchKnowledgeRequest{Query: "新的示例"}); len(got.RawHits) != 0 {
		t.Fatal("deleted source", got)
	}
	waitForEmbeddings(s, 0)
}

func TestCurrentLexicalTerms(t *testing.T) {
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	s := example(t)
	doc := s.source("操作", "复选框 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	hit := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
	if len(hit.RawHits) != 1 || hit.RetrievalMode != s.lexicalMode() || hit.RawHits[0].SourceId != doc.ID.String() {
		t.Fatal(hit)
	}
}

func TestOfflineEncoder(t *testing.T) {
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	s := example(t)
	doc := s.source("操作", "原文 ERR_PARAM_ARRAY_01", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Error("sent query to an invalid endpoint")
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	invalid := httptest.NewServer(liteRTStub("invalid", func(context.Context, string, int) []float64 {
		return []float64{0, 0}
	}))
	defer invalid.Close()
	for _, config := range []struct{ endpoint, model string }{
		{"", "unconfigured"}, {server.URL + "/v1/embeddings", ""}, {server.URL + "/unexpected", "wrong-path"},
		{server.URL + "/v1/embeddings", "unavailable"}, {invalid.URL + "/v1/embeddings", "invalid"},
	} {
		t.Setenv("WIKI_EMBED_URL", config.endpoint)
		t.Setenv("WIKI_EMBED_MODEL", config.model)
		hit := s.query(&retrieve.SearchKnowledgeRequest{Query: "ERR_PARAM_ARRAY_01"})
		if hit.RetrievalMode != s.lexicalMode()+"+encoder-offline" || len(hit.RawHits) != 1 || hit.RawHits[0].SourceId != doc.ID.String() {
			t.Fatalf("expected an explicit lexical fallback for %q, got %v", config.model, hit)
		}
	}
}

func nativeEmbeddingConfig(t testing.TB) (string, string) {
	t.Helper()
	endpoint := os.Getenv("WIKI_TEST_LITERT_URL")
	if endpoint == "" {
		t.Skip("set WIKI_TEST_LITERT_URL to a local LiteRT-LM /v1/embeddings endpoint")
	}
	model := os.Getenv("WIKI_TEST_LITERT_MODEL")
	if model == "" {
		model = "eg2-tv-440m-92dcbea1-v1"
	}
	return endpoint, model
}

func TestNativeEmbeddingGemma2(t *testing.T) {
	endpoint, model := nativeEmbeddingConfig(t)
	t.Setenv("WIKI_EMBED_URL", endpoint)
	t.Setenv("WIKI_EMBED_MODEL", model)
	t.Setenv("WIKI_EMBED_QUERY_TIMEOUT", "90s")
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "4m")
	t.Run("search", nativeImageSearch)
	t.Run("attachments", nativeMultiAttachment)
	t.Run("classification", nativeSemanticRouting)
	t.Run("sections", nativeSectionPlacement)
}

// Distinguish the two documents only by visuals. The query text and the
// snippets have no terms in common. No query bytes become a source or row.
func nativeImageSearch(t *testing.T) {
	s := example(t)
	var ids []string
	for _, asset := range []string{shapeData(t, false), movingSquare(t)} {
		doc := s.source("示例", "图案", nil, map[string]string{"asset": asset})
		_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
		checkCall(t, err)
		ids = append(ids, doc.ID.String())
		waitForEmbeddings(s, len(ids))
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
			!strings.Contains(hit.RetrievalMode, "multimodal-rrf") {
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
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	doc := s.source("指南", "即将撤回的原件", nil, nil)
	_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	received, release := make(chan struct{}), make(chan struct{})
	var pause, resume sync.Once
	useLiteRTStub(t, "withdrawal-test", func(ctx context.Context, text string, _ int) []float64 {
		if strings.Contains(text, "即将撤回的原件") {
			pause.Do(func() { close(received) })
			select {
			case <-release:
			case <-ctx.Done():
				return nil
			}
		}
		return []float64{1, 0}
	})
	unblock := func() { resume.Do(func() { close(release) }) }
	defer unblock()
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
	checkCall(t, s.deleteSource(ctx, doc.ID))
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
	checkCall(t, s.db.QueryRowContext(ctx, `SELECT count(*) FROM search_embeddings WHERE model=?`, indexModelPrefix+"withdrawal-test").Scan(&count))
	if count != 0 {
		t.Fatal("late embedding survived withdrawal")
	}
}

func TestWithdrawalOfQueryAsset(t *testing.T) {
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
	useLiteRTStub(t, "asset-withdrawal", func(ctx context.Context, _ string, _ int) []float64 {
		once.Do(func() { revoked <- s.deleteSource(ctx, doc.ID) })
		return []float64{1, 0}
	})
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
