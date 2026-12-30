package integration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	space "example.com/wiki/internal/biz/contracts/space"
)

func testAnimation(t *testing.T) (string, []byte) {
	t.Helper()
	data := gif.GIF{Delay: []int{20, 20}}
	for _, c := range []color.Color{color.Black, color.White} {
		frame := image.NewPaletted(image.Rect(0, 0, 10, 8), color.Palette{c, color.RGBA{R: 80, A: 255}})
		frame.SetColorIndex(1, 1, 1)
		data.Image = append(data.Image, frame)
	}
	var buf bytes.Buffer
	checkCall(t, gif.EncodeAll(&buf, &data))
	return "data:image/gif;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), buf.Bytes()
}
func TestMediaRequiresCurrentGrant(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	l, f, owner, _ := newLiveTest(t)
	media, original := testAnimation(t)
	doc, err := f.deps.Source.CreateSource(l.ctx, &gen.Source{SpaceId: l.space, Name: "报表", SourceType: "markdown", Config: map[string]string{"content": "设置边框", "asset": media, "version": "raw/import-42"}})
	checkCall(t, err)
	id := doc.ID.String()
	snap, _, err := l.work.Sync(l.ctx, id, false)
	checkCall(t, err)
	asset, err := l.work.GetRawAsset(l.ctx, &retrieve.GetRawAssetRequest{SpaceId: l.space, AssetId: id, Version: snap.Cursor})
	checkCall(t, err)
	if !asset.IsAnimated || asset.Anchor != "p1" || asset.Version != snap.Cursor {
		t.Fatal(asset)
	}
	l.checkHTTP("GET", asset.SignedUrl, "", "", "", 403)
	l.checkHTTP("HEAD", asset.SignedUrl, "", "", "", 403)
	l.checkHTTP("HEAD", asset.SignedUrl, "", owner, "", 200)
	l.checkHTTP("GET", asset.PosterUrl, "", owner, "", 200)
	tid, token, err := l.work.Issue(l.ctx, l.space, "工具", []string{"retrieval:read"})
	checkCall(t, err)
	req, err := http.NewRequestWithContext(l.ctx, http.MethodGet, l.url+asset.SignedUrl, nil)
	checkCall(t, err)
	req.Header.Set("Range", "bytes=0-5")
	checkRange(t, req, 403, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	checkRange(t, req, 206, original[:6])
	_, err = l.work.RevokeAgentToken(l.ctx, &space.RevokeAgentTokenRequest{TokenId: tid, SpaceId: l.space})
	checkCall(t, err)
	checkRange(t, req, 403, nil)
	grant := &retrieve.ShareMediaRequest{SpaceId: l.space, AssetId: id, Version: snap.Cursor, Enabled: true}
	share, err := l.work.ShareMedia(l.ctx, grant)
	checkCall(t, err)
	l.checkHTTP("GET", share.Url, "", "", "", 200)
	l.checkHTTP("GET", strings.Replace(share.Url, "kind=asset", "kind=file", 1), "", "", "", 403)
	grant.Enabled = false
	_, err = l.work.ShareMedia(l.ctx, grant)
	checkCall(t, err)
	l.checkHTTP("GET", share.Url, "", "", "", 403)
	checkCall(t, l.work.DeleteSource(l.ctx, doc.ID))
	l.checkHTTP("GET", asset.SignedUrl, "", owner, "", 403)
}
func checkRange(t *testing.T, req *http.Request, status int, want []byte) {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	checkCall(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	checkCall(t, err)
	if res.StatusCode != status || !strings.Contains(res.Header.Get("Cache-Control"), "no-store") ||
		(want != nil && !bytes.Equal(want, b)) {
		t.Fatalf("status %d, headers %v, bytes %x", res.StatusCode, res.Header, b)
	}
}

func TestJointImageRetrieval(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	media, _ := testAnimation(t)
	product := s.schema(&gen.MetaSchema{Title: "产品", SchemaKey: "apps", InstancePolicy: "strict", InstanceList: "FineReport"})
	s.source("FineReport", "报表工具", product, nil)
	fields := fmt.Sprintf(`[
		{"key":"app","value_type":"relation","applicability":true,"target_type":%q,"required":true},
		{"key":"channel","value_type":"text","applicability":true}
	]`, product.ID.String())
	guide := s.schema(&gen.MetaSchema{
		Title: "操作", SchemaKey: "how", Properties: json.RawMessage(fields),
		Blocks: json.RawMessage(`[{"key":"steps","title":"操作","rule":"procedure"}]`),
	})
	doc := s.source("媒体", "## 操作\n\n1. 打开设置 ERR_PARAM_ARRAY_01\n\n2. 启用控制面板", guide, map[string]string{
		"asset": media, "asset_anchor": "p3", "@values": `{"app":"FineReport"}`,
		"@scopes": `{"p2":[{"subject":"FineReport","values":{"channel":"10.0"}},{"subject":"FineReport","values":{"channel":"11.0"}}],
		             "p3":[{"subject":"FineReport","values":{"channel":"11.0"}}]}`,
	})
	s.refresh("succeeded")
	q := &retrieve.SearchKnowledgeRequest{Subject: "FineReport", ImageData: media, Conditions: map[string]string{"channel": "10.0"}}
	if hit := s.query(q); len(hit.ResolvedAssets)+len(hit.WikiHits)+len(hit.RawHits) != 0 {
		t.Fatal("wrong condition", hit)
	}
	q.Query = "ERR_PARAM_ARRAY_01"
	if hit := s.query(q); len(hit.WikiHits) != 1 || hit.WikiHits[0].StepNo != 1 || len(hit.ResolvedAssets) != 0 {
		t.Fatal("10.0 must retain its own step without the 11.0 animation", hit)
	}
	q.Query = ""
	q.Conditions["channel"] = "11.0"
	got := s.query(q)
	if len(got.WikiHits) != 1 || got.WikiHits[0].StepNo != 2 || len(got.RawHits) != 1 || len(got.ResolvedAssets) != 1 {
		t.Fatal(got)
	}
	hit := got.WikiHits[0]
	if hit.Authoritative || got.RawHits[0].Authoritative || hit.Coverage != "covered" {
		t.Fatal("retrieval evidence cannot establish a fact", got)
	}
	key := doc.ID.String() + "@" + hit.Version
	if asset := got.ResolvedAssets[key]; asset == nil || asset.Anchor != "p3" || !asset.IsAnimated {
		t.Fatal(got)
	}
	raw, err := s.work.ReadRawSource(t.Context(), &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: hit.SourceId, Version: hit.Version, Anchor: hit.Anchor})
	checkCall(t, err)
	if raw.Content != "2. 启用控制面板" || len(raw.CitedBy) != 1 {
		t.Fatal(raw)
	}
	testEmbedding(t, s, media)
}

func testEmbedding(t *testing.T, s scenario, media string) {
	t.Helper()
	var queries, frames, joint atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model  string
			Inputs []struct {
				Text   string
				Images []string
			}
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Model != "test-vision" {
			http.Error(w, "bad input", 400)
			return
		}
		vectors := [][]float64{}
		for _, sample := range request.Inputs {
			vector := []float64{0, 1}
			if sample.Text == "显示开关在哪里" || sample.Text == "开关 switch" {
				if sample.Text == "开关 switch" && len(sample.Images) >= 2 {
					joint.Add(1)
				}
				queries.Add(1)
				vector = []float64{1, 0}
			}
			if len(sample.Images) >= 2 && strings.Contains(sample.Text, "控制面板") {
				frames.Add(1)
				vector = []float64{1, 0}
			}
			vectors = append(vectors, vector)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": vectors})
	}))
	defer server.Close()
	t.Setenv("WIKI_EMBED_URL", server.URL)
	t.Setenv("WIKI_EMBED_MODEL", "test-vision")
	for _, input := range [][2]string{{"显示开关在哪里", ""}, {"显示开关在哪里", ""}, {"开关 switch", media}} {
		h := s.query(&retrieve.SearchKnowledgeRequest{Subject: "FineReport", Query: input[0], ImageData: input[1], Conditions: map[string]string{"channel": "11.0"}})
		if len(h.WikiHits) != 1 || h.WikiHits[0].StepNo != 2 || !strings.Contains(h.RetrievalMode, "multimodal-rrf") {
			t.Fatal(h)
		}
	}
	if queries.Load() != 3 || frames.Load() != 2 || joint.Load() != 1 {
		t.Fatalf("query persisted or raw and Wiki frames not encoded once each: queries=%d, frames=%d, joint=%d", queries.Load(), frames.Load(), joint.Load())
	}
}
