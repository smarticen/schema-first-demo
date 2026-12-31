package integration

import (
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	"example.com/wiki/internal/biz"
)

func TestMentionsKeepOriginalEvidenceAndResolveAmbiguity(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "products", InstancePolicy: "strict", InstanceList: "报表管理|报表台"})
	guide := s.schema(&domain.MetaSchema{Title: "文档", SchemaKey: "docs"})
	const original = "打开报表台，再检查报表管理。"
	s.source("入门", original, guide, nil)
	s.refresh("succeeded")
	prior := s.read("docs/入门.md")
	item := prior.Entries[0].Id
	s.source("报表管理", "配置示例", product, nil)
	s.refresh("succeeded")
	page := s.read(prior.PageKey)
	if page.Entries[0].Id != item || page.Entries[0].Support[0].Excerpt != original || page.Summary != original || strings.Count(page.MarkdownBody, "[[wiki:products/报表管理.md|") != 2 {
		t.Fatal("a link changed the statement or was not materialized", page)
	}
	edges, err := s.work.GraphEdges(t.Context(), s.space)
	checkCall(t, err)
	if !slices.Contains(edges, biz.Edge{From: prior.PageKey, To: "products/报表管理.md", Kind: "inline"}) {
		t.Fatal(edges)
	}
	result := s.query(&retrieval.SearchKnowledgeRequest{Query: "打开报表台"})
	if !slices.ContainsFunc(result.WikiHits, func(h *retrieval.SearchHit) bool { return h.PageKey == prior.PageKey && h.Snippet == original }) {
		t.Fatal("presentation markup leaked into retrieval", result.WikiHits)
	}
	s.source("报表台", "不同的对象", guide, nil)
	s.refresh("succeeded")
	ambiguous := s.read(prior.PageKey)
	if !strings.Contains(ambiguous.MarkdownBody, "打开报表台，再") || strings.Contains(ambiguous.MarkdownBody, "|报表台]]") || ambiguous.Entries[0].Id != item {
		t.Fatal("an ambiguous alias remained linked", ambiguous)
	}
	run, err := s.work.Refresh(t.Context(), s.space, true, nil)
	checkCall(t, err)
	if run.State != "succeeded" || run.Changed != 0 || s.read(prior.PageKey).Entries[0].Id != item {
		t.Fatal(run)
	}
}
