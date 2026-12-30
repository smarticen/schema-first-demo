package integration

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func scopedMedia(s scenario, media string) *gen.Source {
	s.Helper()
	app := s.schema(&gen.MetaSchema{Title: "服务", SchemaKey: "services", Properties: json.RawMessage(
		`[{"key":"areas","value_type":"text","multiple":true,"required":true}]`)})
	s.source("东站", "东站服务", app, map[string]string{"areas": "华东"})
	s.source("西站", "西站服务", app, map[string]string{"areas": "华西"})
	fields := fmt.Sprintf(`[
		{"key":"service","value_type":"relation","applicability":true,"target_type":%q,"required":true},
		{"key":"region","value_type":"text","ref_relation_prop":"service.areas","applicability":true},
		{"key":"tier","value_type":"text","value_policy":"strict","options":"银卡\n金卡","applicability":true},
		{"key":"day","value_type":"date","applicability":true}
	]`, app.ID.String())
	guide := s.schema(&gen.MetaSchema{Title: "操作", SchemaKey: "tasks", Properties: json.RawMessage(fields),
		Blocks: json.RawMessage(`[{"key":"steps","title":"操作","rule":"procedure"}]`)})
	doc := s.source("重印车票", "## 操作\n\n1. 启用打印机 ERR_RETRY_PRINT", guide, map[string]string{
		"asset": media, "asset_anchor": "p2", "@values": `{"service":"东站"}`,
		"@scopes": `{"p2":[{"subject":"东站","unrestricted":["region","tier","day"]}]}`,
	})
	s.refresh("succeeded")
	return doc
}

func TestScopedEvidenceAllStillRequiresRegisteredValuesAndMedia(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	s := example(t)
	media, _ := testAnimation(t)
	doc := scopedMedia(s, media)
	topic := s.read("services/东站.md").TopicId
	for _, who := range []string{"东站", topic} {
		q := &retrieve.SearchKnowledgeRequest{Subject: who, ImageData: media, Conditions: map[string]string{"region": "华东", "tier": "金卡", "day": "2024-02-29"}}
		got := s.query(q)
		if who == "" || len(got.WikiHits) != 1 || len(got.RawHits) != 1 || len(got.ResolvedAssets) != 1 || got.WikiHits[0].StepNo != 1 {
			t.Fatal("lost an exact, backed procedure and its own animation", who, got)
		}
		for _, hit := range []*retrieve.SearchHit{got.WikiHits[0], got.RawHits[0]} {
			if hit.Coverage != "covered" || hit.Authoritative || len(hit.Support) != 1 || !slices.ContainsFunc(hit.Support[0].Required, func(ref string) bool { return strings.HasSuffix(ref, "#field/areas") }) {
				t.Fatal("missing object-specific support", hit)
			}
		}
	}
	for _, test := range []struct{ owner, axis, value string }{
		{"东站", "region", "华西"}, {"东站", "region", " 华东"}, {"东站", "tier", "钻石卡"},
		{"东站", "day", "2026-02-29"}, {"东站", "day", "0000-01-01"}, {"东站", "unknown", "华东"},
		{"西站", "region", "华东"}, {"未登记", "region", "华东"},
	} {
		q := &retrieve.SearchKnowledgeRequest{Subject: test.owner, ImageData: media, Conditions: map[string]string{test.axis: test.value}}
		if got := s.query(q); len(got.WikiHits)+len(got.RawHits)+len(got.ResolvedAssets) != 0 {
			t.Errorf("invalid scope leaked a step or media: %+v %+v", test, got)
		}
	}
	for _, invalid := range []string{
		`{"p2":[{"subject":"东站","values":{"tier":"钻石卡"},"unrestricted":["day","region"]}]}`,
		`{"p2":[{"subject":"东站","values":{"day":"2026-02-29"},"unrestricted":["tier","region"]}]}`,
	} {
		doc.Config["@scopes"] = invalid
		s.saveAndSync(doc)
		s.refresh("failed")
		q := &retrieve.SearchKnowledgeRequest{Subject: "东站", ImageData: media, Conditions: map[string]string{"day": "2026-02-29", "tier": "钻石卡"}}
		if got := s.query(q); len(got.WikiHits)+len(got.RawHits)+len(got.ResolvedAssets) != 0 {
			t.Fatal("unpublished malformed row leaked", got)
		}
	}
}
