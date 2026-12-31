package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	source "example.com/wiki/internal/domain/contracts/source"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/biz"
)

func TestDirectoryUsesEvidenceTuples(t *testing.T) {
	s := example(t)
	productScopes(s)
	for _, test := range []struct {
		subject, edition, deploy string
		count                    int32
	}{
		{"BI", "6.1.4+", "私有化", 1}, {"BI", "6.1.5", "私有化", 0},
		{"FR", "6.1.4+", "公有云", 1},
		{"FR", "6.1.4+", "私有化", 0},
		{"BI", "6.1.5", "公有云", 0},
		{"BI", "6.0", "私有化", 0},
		{"BI", "未知编号", "私有化", 0},
	} {
		filters := map[string]string{"belongs": test.subject, "edition": test.edition, "deploy": test.deploy}
		out, err := s.work.BrowseDirectory(t.Context(), &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "how", Filters: filters})
		checkCall(t, err)
		if out.Total != test.count {
			t.Errorf("%v: got %d", filters, out.Total)
		}
	}
	_, err := s.work.SearchKnowledge(t.Context(), &retrieve.SearchKnowledgeRequest{SpaceId: s.space, Query: "ERR_002", Filters: map[string]string{"edition": "6.1.5"}, Conditions: map[string]string{"edition": "6.0"}})
	if err == nil {
		t.Fatal("contradictory conditions must be rejected")
	}
}

func TestExplicitUnknownAndRestoration(t *testing.T) {
	s := example(t)
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "topics", Properties: json.RawMessage(`[{"key":"area","value_type":"text","applicability":true}]`)})
	raw := s.source("开通", "恢复出厂设置", guide, map[string]string{"area": "甲", "@scopes": `{"p1":[{"unknown":["area"]}]}`})
	v1 := s.saveAndSync(raw)
	s.refresh("succeeded")
	s.review(s.read("topics/开通.md"), 0, "questioned")
	query := &retrieve.SearchKnowledgeRequest{Query: "恢复出厂", Conditions: map[string]string{"area": "甲"}}
	h := s.query(query)
	if len(h.WikiHits)+len(h.RawHits) != 0 {
		t.Fatal("default became fact despite an explicit unknown", h.WikiHits)
	}
	raw.Config["content"] = "恢复前先备份"
	s.saveAndSync(raw)
	raw.Config["content"] = "恢复出厂设置"
	if v := s.saveAndSync(raw); v == v1 {
		t.Fatal("restoration recycled old observation")
	}
	s.refresh("succeeded")
	if p := s.read("topics/开通.md"); p.Entries[0].Quality != "quoted" {
		t.Fatal("old certificate restored", p)
	}
}

func TestScopedReviewLosesWithdrawnPolicy(t *testing.T) {
	s := example(t)
	entity := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "platforms", Properties: json.RawMessage(`[{"key":"labels","value_type":"text","multiple":true,"required":true}]`)})
	guide := s.schema(&domain.MetaSchema{Title: "说明", SchemaKey: "docs", Properties: json.RawMessage(fmt.Sprintf(
		`[{"key":"subject","value_type":"relation","target_type":%q,"applicability":true,"required":true},{"key":"series","value_type":"text","ref_relation_prop":"subject.labels","applicability":true}]`, entity.ID.String()))})
	policy := s.source("发行说明", "发行清单", entity, map[string]string{"topic": "A", "@values": `{"labels":["5.0","6.0"]}`, "@rules": `{"labels":"literal"}`})
	s.source("登记表", "发行清单", entity, map[string]string{"topic": "A", "@values": `{"labels":["5.0","6.0"]}`})
	s.source("升级", "升级前备份", guide, map[string]string{"subject": "A", "series": "5.0", "@scopes": `{"p1":[{"subject":"A","values":{"series":"5.0"}}]}`})
	s.refresh("succeeded")
	key := "docs/升级.md"
	first := s.read(key)
	if len(first.Entries[0].Scopes[0].ContextEvidence) != 2 {
		t.Fatal("missing catalogue provenance", first)
	}
	s.review(first, 0, "questioned")
	q := &retrieve.SearchKnowledgeRequest{Query: "升级前", Subject: "A", Conditions: map[string]string{"series": "5.0"}}
	if h := s.query(q).WikiHits; len(h) != 1 || h[0].Authoritative || h[0].Coverage != "covered" || h[0].Quality != "questioned" {
		t.Fatal("missing declared coverage", h)
	}
	checkCall(t, s.deleteSource(t.Context(), policy.ID))
	if page := s.read("platforms/a.md"); page.Comparisons["labels"] != "" {
		t.Fatal("orphaned comparison", page)
	}
	changed := s.read(key)
	affected := changed.Entries[0]
	if affected.Quality != "quoted" || len(affected.Scopes[0].ContextEvidence) != 1 {
		t.Fatal("withdrawal did not propagate", changed)
	}
	q.Conditions["series"] = "5.0.3"
	if h := s.query(q); len(h.WikiHits)+len(h.RawHits) != 0 {
		t.Fatal("orphaned policy still active", h)
	}
	s.refresh("succeeded")
	if s.read(key).Entries[0].Quality != "quoted" {
		t.Fatal("superseded decision returned")
	}
}

func TestSharedPredicateAcrossPages(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "资料", SchemaKey: "manual"})
	add := func(name, body string) *domain.Source {
		doc := s.source(name, body, nil, nil)
		v := s.saveAndSync(doc)
		_, err := s.work.ClassifyDocument(t.Context(), &source.ClassifyDocumentRequest{SpaceId: s.space, SourceId: doc.ID.String(), BaseVersion: v, Targets: []*source.Classification{{
			SchemaId: kind.ID.String(), AssertionKeys: map[string]string{"p1": "A 平台附件上限"},
		}}})
		checkCall(t, err)
		return doc
	}
	a := add("限制", "附件上限为 10 MB")
	s.refresh("succeeded")
	s.review(s.read("manual/限制.md"), 0, "questioned")
	b := add("用户须知", "文件不能超过 50 MB")
	s.refresh("succeeded")
	if s.read("manual/用户须知.md").Quality != "conflict" || s.read("manual/限制.md").Quality != "conflict" {
		t.Fatal("unmatched counterevidence", s.inspect())
	}
	q := &retrieve.SearchKnowledgeRequest{Query: "附件上限", TopK: 1, SourceId: a.ID.String()}
	if h := s.query(q).WikiHits; len(h) != 1 || h[0].Authoritative || h[0].Quality != "conflict" {
		t.Fatal("filter hid a conflict", h)
	}
	checkCall(t, s.deleteSource(t.Context(), b.ID))
	s.refresh("succeeded")
	if h := s.query(q).WikiHits; len(h) != 1 || h[0].Authoritative {
		t.Fatal("deleting a conflict revived an old review", h)
	}
}

func TestSelectionPinnedToEditorObservation(t *testing.T) {
	var changes map[string][]byte
	checkCall(t, json.Unmarshal(browserUpdates, &changes))
	s := example(t)
	ctx := t.Context()
	schema := s.schema(&domain.MetaSchema{Title: "观测", SchemaKey: "notes"})
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: "夜空"}, false, changes["base"])
	checkCall(t, err)
	read := func() biz.Snapshot { snap, err := s.work.Read(ctx, s.space, id, ""); checkCall(t, err); return snap }
	classify := func() {
		_, err := s.work.ClassifyDocument(ctx, &source.ClassifyDocumentRequest{SpaceId: s.space, SourceId: id, BaseVersion: read().Cursor, Targets: []*source.Classification{{SchemaId: schema.ID.String(), Anchors: []string{"p1"}}}})
		checkCall(t, err)
	}
	classify()
	s.refresh("succeeded")
	apply := func(key string) {
		_, err := s.work.ApplyChanges(ctx, biz.Mutation{Space: s.space, ID: id, Key: key, Peer: biz.Presence{Client: key}, Payload: changes[key]})
		checkCall(t, err)
	}
	apply("left")
	s.complete(id)
	v := read()
	if v.Attributes["@recheck"] != "true" || !strings.Contains(v.Content, "月相") {
		t.Fatal(v)
	}
	apply("comment")
	if read().Cursor != v.Cursor {
		t.Fatal("discussion changed revision while waiting for rebinding")
	}
	s.refresh("failed")
	if p := s.read("notes/夜空.md"); p.Quality != "pending" || p.MarkdownBody == v.Content {
		t.Fatal("selection followed changed text", p)
	}
	classify()
	s.refresh("succeeded")
	if p := s.read("notes/夜空.md"); p.Quality != "current" || p.MarkdownBody != v.Content {
		t.Fatal("cannot recover selection", p)
	}
}
