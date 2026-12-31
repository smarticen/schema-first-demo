package integration

import (
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// The restore races with the frozen release using real transactions. After
// the first merge succeeds a draft must not turn its route into an archive.
func TestBlueprintFrozenMergeSurvivesUndoAndSecondMerge(t *testing.T) {
	s, barrier := freezeScenario(t)
	a := s.schema(&domain.MetaSchema{Title: "原卡", SchemaKey: "a"})
	b := s.schema(&domain.MetaSchema{Title: "权益卡", SchemaKey: "b"})
	c := s.schema(&domain.MetaSchema{Title: "新卡", SchemaKey: "c"})
	rel := &meta.PropertyDef{Key: "item", Label: "所属卡", ValueType: "relation", TargetType: a.ID.String(), Required: true}
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: encodeSchema(t, []*meta.PropertyDef{rel})})
	raw := s.source("周末卡", "周末凭证", a, nil)
	s.source("指南页", "申领须知", guide, map[string]string{"item": "周末卡"})
	s.refresh("succeeded")
	owner := s.read("a/周末卡.md").TopicId
	checkCall(t, confirmInbound(s, a, b, inboundReceipt(s, a, b)))
	barrier.during(s, "succeeded", func() {
		checkCall(t, restoreInbound(s, a))
		if len(s.inspect().Pending) != 0 {
			t.Fatal("restore was not recorded as latest target")
		}
	})
	a = loadTarget(s, a)
	if s.read("guide/指南页.md").Attributes["item"] != "b/周末卡.md" {
		t.Fatal("frozen merge did not publish")
	}
	obsolete := false
	for _, change := range s.inspect().Pending {
		if change.SchemaId == a.ID.String() {
			obsolete = change.Strategy == "obsolete" && len(change.BlockedBy) > 0
		}
	}
	if !obsolete {
		t.Fatal("late draft did not require adjustment")
	}
	if _, err := s.createSource(t.Context(), &domain.Source{SpaceId: s.space, Name: "借用旧类型", SourceType: "markdown", Config: map[string]string{"schema_id": a.ID.String(), "content": "新原稿"}}); err == nil {
		t.Fatal("stale target accepted a new source under a retired identifier")
	}
	if err := s.retire(a, "archive", ""); err == nil || !strings.Contains(err.Error(), "过期目标") {
		t.Fatal("rewrote a published disposition", err)
	}
	report, err := s.work.PreviewEvolution(t.Context(), &meta.PreviewEvolutionRequest{SpaceId: s.space, Proposed: &meta.MetaSchema{Id: a.ID.String(), Version: a.Version}, Retirement: "restore"})
	checkCall(t, err)
	if report.Strategy != "obsolete" || len(report.BlockedBy) > 0 || report.CoverageToken == "" {
		t.Fatalf("no recovery path %+v", report)
	}
	if err := s.retire(a, "restore", ""); err == nil {
		t.Fatal("discarded dependencies without a receipt")
	}
	_, err = s.work.RetireSchema(t.Context(), &meta.RetireSchemaRequest{SpaceId: s.space, Id: a.ID.String(), Version: a.Version, Strategy: "restore", MergeReview: report.CoverageToken})
	checkCall(t, err)
	if len(s.inspect().Pending) != 0 {
		t.Fatal("stale target remained", s.inspect().Pending)
	}
	different := *raw
	different.Config = map[string]string{"content": "借用原稿的旧标识", "@targets": `[{"key":"new_slot","schema_id":"` + a.ID.String() + `"}]`}
	if _, err = s.updateSource(t.Context(), &different); err == nil {
		t.Fatal("a newly added source slot reused the old type")
	}
	raw.Config["content"] = "补充周末凭证"
	s.saveAndSync(raw)
	s.refresh("succeeded")
	if s.read("b/周末卡.md").TopicId != owner {
		t.Fatal("forgot the committed first merge")
	}
	checkCall(t, confirmInbound(s, b, c, inboundReceipt(s, b, c)))
	s.refresh("succeeded")
	if s.read("a/周末卡.md").TopicId != owner || s.read("guide/指南页.md").Attributes["item"] != "c/周末卡.md" {
		t.Fatal("chain lost original topic")
	}
	raw.Config["content"] = "二次迁移后补充凭证"
	s.saveAndSync(raw)
	s.refresh("succeeded")
	page := s.read("c/周末卡.md")
	if page.TopicId != owner || len(page.Entries) == 0 || page.Entries[0].Text != "二次迁移后补充凭证" {
		t.Fatal("lost the source binding on its second revision", page)
	}
}
