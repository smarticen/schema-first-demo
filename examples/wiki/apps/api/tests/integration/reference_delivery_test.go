package integration

import (
	"encoding/json"
	"testing"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

func TestReferenceRequiresSeparateOriginal(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "说明", SchemaKey: "reference",
		Questions: json.RawMessage(`[{"id":"opening","label":"开关","primary_kind":"none"}]`)})
	header := func() map[string]string { return map[string]string{"topic": "打印"} }
	claim := `{"topic_id":"$page","question_id":"opening","owner_id":"$topic","primary":{"kind":"none"},"value":"开","requires":["p1"]}`
	joint := s.source("证据", "NOTE_836 联合材料\n\nNOTE_836 同一原件的其他段落\n\n"+factBlock(claim), kind, header())
	// Unlabelled first summaries from distinct originals would compete
	// for the same local assertion. Give each independent note its own
	// named field so the positive case starts with a conflict-free page.
	// An ordinary mention and an unrelated Markdown delimiter can hit the
	// candidate index. Only an actual declaration excludes the observation.
	one := s.source("背景", "背景：NOTE_836 背景资料，另见 ares-facts 说明与 ~~~ 示例", kind, header())
	two := s.source("说明文件", "术语：NOTE_836 术语定义", kind, header())
	s.source("步骤", "1. 操作：NOTE_836 操作步骤", kind, header())
	visual := header()
	visual["asset"] = shapeData(t, false)
	s.source("附图", "图示：NOTE_836 配图", kind, visual)
	s.source("其他主题", "NOTE_836 无关", kind, nil)
	s.refresh("succeeded")
	page := s.read("reference/打印.md")
	if page.Quality != "current" {
		t.Fatal("expected independent statements", page.Quality)
	}
	topic := page.TopicId
	req := &retrieve.SearchKnowledgeRequest{TopK: 20, Query: "NOTE_836", EvidenceBudget: 1,
		Fact: &retrieve.FactSelector{TopicId: topic, OwnerId: topic, QuestionId: "opening", Primary: &retrieve.Point{Kind: "none"}}}
	verify := func(want string) {
		t.Helper()
		got := s.query(req)
		if got.Decision.Status != "unavailable" || got.Decision.Value != "" || len(got.Decision.Evidence) != 0 ||
			len(got.WikiHits) != 0 || len(got.RawHits) != 1 || len(got.ResolvedSources) != 1 || len(got.ResolvedAssets) != 0 {
			t.Fatal(jsonString(got))
		}
		h := got.RawHits[0]
		if (want != "" && h.SourceId != want) || h.SourceId != one.ID.String() && h.SourceId != two.ID.String() ||
			h.Authoritative || h.Coverage != "" || h.StepNo != 0 || len(h.Conditions) != 0 || len(h.AssetIds) != 0 ||
			len(h.CitationIds) != 1 || len(h.Support) != 1 || len(h.Support[0].Required) != 1 || h.Support[0].Required[0] != h.CitationIds[0] {
			t.Fatal(h)
		}
	}
	verify("")
	req.SourceId = one.ID.String()
	verify(one.ID.String())
	req.SourceId = joint.ID.String()
	if restricted := s.query(req); len(restricted.RawHits)+len(restricted.WikiHits)+len(restricted.ResolvedSources) != 0 {
		t.Fatal("partial witness was quoted", restricted)
	}
	req.SourceId = ""
	req.EvidenceBudget = 2
	s.decision(req, "certain", "开")
	req.EvidenceBudget = 1
	req.Fact.Primary = nil
	if incomplete := s.query(req); incomplete.Decision.Status != "incomplete" || len(incomplete.RawHits)+len(incomplete.WikiHits) != 0 {
		t.Fatal("incomplete selection produced unrelated results", incomplete)
	}
	// Two different observations of the same field are a conflict.
	// A restrictive display budget must not turn them into references.
	s.source("背景补充", "背景：NOTE_836 相反说明", kind, header())
	s.refresh("succeeded")
	if p := s.read(page.PageKey); p.Quality != "conflict" {
		t.Fatal("missing conflicting summaries", p.Quality)
	}
	req.Fact.Primary = &retrieve.Point{Kind: "none"}
	req.SourceId = one.ID.String()
	got := s.query(req)
	if got.Decision.Status != "unavailable" || len(got.RawHits)+len(got.WikiHits)+len(got.ResolvedSources)+len(got.ResolvedAssets) != 0 {
		t.Fatal("a conflicting description was quoted", got)
	}
}
