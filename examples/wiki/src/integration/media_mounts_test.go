package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	source "example.com/wiki/internal/biz/contracts/source"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

func mountPair(s scenario, text string) *wiki.UploadDocumentResponse {
	s.Helper()
	doc, err := s.work.UploadDocument(s.Context(), &wiki.UploadDocumentRequest{
		SpaceId: s.space, Filename: "示例.md", Content: []byte(text),
	})
	checkCall(s.T, err)
	return doc
}

func TestMediaAttachmentsNeedUniqueSteps(t *testing.T) {
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	kind := s.schema(&gen.MetaSchema{Title: "说明", SchemaKey: "guides",
		Blocks: json.RawMessage(`[{"key":"steps","title":"操作","rule":"procedure"}]`)})
	photo, animation := shapeData(t, false), movingSquare(t)
	doc := mountPair(s, "## 操作\n\n1. 选择 ![设置]("+photo+")\n2. 保存 ![演示]("+animation+")")
	_, err := s.work.ClassifyDocument(t.Context(), &source.ClassifyDocumentRequest{
		SpaceId: s.space, SourceId: doc.Id, BaseVersion: doc.Version,
		Targets: []*source.Classification{{SchemaId: kind.ID.String(), Topic: "实例"}},
	})
	checkCall(t, err)
	other := s.source("未标行", "## 操作\n\n1. 初始化\n2. 触发", kind, map[string]string{"asset": animation, "asset_anchor": "p2"})
	s.refresh("succeeded")
	if page := s.read("guides/未标行.md"); len(page.Entries) != 2 || len(page.Entries[0].MediaRefs)+len(page.Entries[1].MediaRefs) != 0 {
		t.Fatal("unpositioned media attributed to a specific step", page)
	}
	raw, err := s.work.ReadRawSource(t.Context(), &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: other.ID.String(), Anchor: "p2"})
	checkCall(t, err)
	if len(raw.MediaIds) != 1 {
		t.Fatal("original media missing", raw)
	}
	page := s.read("guides/实例.md")
	if len(page.Entries) != 2 || len(page.Entries[0].MediaRefs) != 1 || len(page.Entries[1].MediaRefs) != 1 ||
		!strings.HasPrefix(page.Entries[0].MediaRefs[0], doc.Id+"@") || !strings.HasPrefix(page.Entries[1].MediaRefs[0], doc.Id+"~2@") {
		t.Fatal("attachments crossed steps", page)
	}
	h := s.query(&retrieve.SearchKnowledgeRequest{ImageData: animation})
	for _, item := range h.WikiHits {
		if item.PageKey != "guides/实例.md" || item.StepNo != 2 {
			t.Fatal("image lookup promoted a different step", item)
		}
	}
	if len(h.WikiHits) != 1 || len(h.RawHits) != 1 || h.RawHits[0].SourceId != doc.Id {
		t.Fatal("missing image hits", h)
	}
}

// Both images have one paragraph and identical text. A high cosine
// threshold rules out their pooled vector. Only the second mount matches.
func TestSemanticMediaOrderAndRemoval(t *testing.T) {
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	doc := mountPair(s, "![封面]("+shapeData(t, false)+") ![录屏]("+movingSquare(t)+")")
	s.refresh("succeeded")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Inputs []struct {
				Text   string
				Images []string
			}
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		var vectors [][]float64
		for _, input := range req.Inputs {
			v := []float64{1, 0}
			if input.Text == "运动轨迹" || len(input.Images) > 1 && strings.HasPrefix(input.Text, "录屏\n") {
				v = []float64{0, 1}
			}
			vectors = append(vectors, v)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": vectors})
	}))
	defer server.Close()
	t.Setenv("WIKI_EMBED_URL", server.URL)
	t.Setenv("WIKI_EMBED_MODEL", "mount-test")
	t.Setenv("WIKI_EMBED_THRESHOLD", "0.999")
	req := &retrieve.SearchKnowledgeRequest{Query: "运动轨迹"}
	assertFirstMount(s, doc.Id+"~2", s.query(req), "录屏")
	count := func(want int) {
		t.Helper()
		var n int
		checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM media_embeddings WHERE space_id=?", s.space).Scan(&n))
		if n != want {
			t.Fatalf("mount vectors=%d want=%d", n, want)
		}
	}
	count(4)
	setVisibilityHold(s, doc.Id, true)
	if h := s.query(req); len(h.ResolvedAssets)+len(h.RawHits)+len(h.WikiHits) > 0 {
		t.Fatal("a held mount granted retrieval", h)
	}
	setVisibilityHold(s, doc.Id, false)
	assertFirstMount(s, doc.Id+"~2", s.query(req), "录屏")
	_, err := s.work.UploadDocument(t.Context(), &wiki.UploadDocumentRequest{
		SpaceId: s.space, ReplaceId: doc.Id, BaseVersion: doc.Version, Filename: "示例.md", Content: []byte("无插图"),
	})
	checkCall(t, err)
	s.refresh("succeeded")
	count(0)
	if h := s.query(req); len(h.ResolvedAssets)+len(h.RawHits)+len(h.WikiHits) > 0 {
		t.Fatal("a removed mount remained current", h)
	}
}

func assertFirstMount(s scenario, id string, h *retrieve.SearchKnowledgeResponse, caption string) {
	s.Helper()
	for _, list := range [][]*retrieve.SearchHit{h.RawHits, h.WikiHits} {
		if len(list) != 1 || len(list[0].AssetIds) != 2 || !strings.HasPrefix(list[0].AssetIds[0], id+"@") {
			s.Fatal("wrong attachment order", id, list, h.RetrievalMode)
		}
		key, _, _ := strings.Cut(list[0].AssetIds[0], "#")
		m := h.ResolvedAssets[key]
		if m == nil || m.Anchor != "p1" || m.Caption != caption || m.PosterUrl == "" || m.SignedUrl == "" {
			s.Fatal("invalid mount metadata", m)
		}
	}
}

func TestNativeMultiAttachment(t *testing.T) {
	endpoint := os.Getenv("WIKI_TEST_CLIP_URL")
	if endpoint == "" {
		t.Skip("set WIKI_TEST_CLIP_URL to the reference encoder")
	}
	model := os.Getenv("WIKI_TEST_CLIP_MODEL")
	if model == "" {
		model = "cn-clip-b16-v1-1e714f39979de72da95299fb"
	}
	t.Setenv("WIKI_EMBED_QUERY_TIMEOUT", "90s")
	t.Setenv("WIKI_EMBED_BATCH_TIMEOUT", "3m")
	s := embeddingFixture(t, endpoint, model)
	doc := mountPair(s, "![图案]("+shapeData(t, false)+") ![图案]("+movingSquare(t)+")")
	s.refresh("succeeded")
	waitForEmbeddings(s, 2)
	for _, pair := range [][2]string{{"蓝色圆形", doc.Id}, {"红色正方形", doc.Id + "~2"}} {
		h := s.query(&retrieve.SearchKnowledgeRequest{Query: pair[0]})
		if !strings.Contains(h.RetrievalMode, "multimodal-rrf") {
			t.Fatal(h.RetrievalMode)
		}
		assertFirstMount(s, pair[1], h, "图案")
	}
}

func TestMixedPageIndependentRecall(t *testing.T) {
	s := embeddingFixture(t, "", "")
	kind := s.schema(&gen.MetaSchema{Title: "操作", SchemaKey: "operations"})
	a := s.source("不可用", "HIDE_803", kind, map[string]string{"topic": "备份"})
	b := s.source("独立原件", "KEEP_802", kind, map[string]string{"topic": "备份"})
	s.refresh("succeeded")
	setVisibilityHold(s, a.ID.String(), true)
	// Simulate a missing rebuildable raw projection. With no reverse lift,
	// the remaining Wiki observation must still be independently searchable.
	checkCall(t, s.Q(t.Context()).ClearRawSearch(t.Context(), queries.ClearRawSearchParams{
		SpaceID: s.space, Subject: b.ID.String(),
	}))
	h := s.query(&retrieve.SearchKnowledgeRequest{Query: "KEEP_802"})
	if !strings.Contains(h.RetrievalMode, s.lexicalMode()) || len(h.WikiHits) != 1 || len(h.RawHits) != 0 ||
		h.WikiHits[0].SourceId != b.ID.String() || len(h.ResolvedSources) != 1 {
		t.Fatal("independent Wiki recall lost", h)
	}
	if old := s.query(&retrieve.SearchKnowledgeRequest{Query: "HIDE_803"}); len(old.WikiHits)+len(old.RawHits) > 0 {
		t.Fatal("stale entry influenced the result", old)
	}
}
