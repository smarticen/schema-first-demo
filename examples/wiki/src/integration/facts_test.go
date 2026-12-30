package integration

import (
	"encoding/json"
	"fmt"
	"testing"

	gen "example.com/wiki/internal/biz"
	retrieval "example.com/wiki/internal/biz/contracts/retrieval"
)

func switchType(s scenario) *gen.MetaSchema {
	return s.schema(&gen.MetaSchema{Title: "设置", SchemaKey: "settings",
		Properties: json.RawMessage(`[{"key":"label","value_type":"text"},{"key":"region","value_type":"text"},{"key":"plan","value_type":"text"}]`),
		Questions:  json.RawMessage(`[{"id":"switch","label":"开关状态","primary_kind":"text","primary_field":"label"},{"id":"edition","label":"套餐","primary_kind":"none","axis_ids":["region","plan"]}]`)})
}

func switchClaim(topic, label, value string) string {
	return fmt.Sprintf(`{"topic_id":%q,"question_id":"switch","owner_id":"$topic","primary":{"kind":"text","text":%q},"value":%q}`, topic, label, value)
}
func factBlock(contents string) string { return "```ares-facts\n[" + contents + "]\n```" }
func switchRequest(topic, label string) *retrieval.SearchKnowledgeRequest {
	return &retrieval.SearchKnowledgeRequest{TopK: 1, Fact: &retrieval.FactSelector{TopicId: topic, OwnerId: topic, QuestionId: "switch", Primary: &retrieval.Point{Kind: "text", Text: label}}}
}
func (s scenario) decision(req *retrieval.SearchKnowledgeRequest, status, value string) *retrieval.FactDecision {
	s.Helper()
	res := s.query(req)
	d := res.Decision
	if d == nil || d.Status != status || d.Value != value || (status == "certain") != (len(d.Evidence) > 0) {
		s.Fatalf("want %q %q, got %s", status, value, jsonString(d))
	}
	for _, ref := range d.Evidence {
		found := false
		for k := range res.ResolvedSources {
			if len(ref) > len(k) && ref[:len(k)+1] == k+"#" {
				found = true
			}
		}
		if !found {
			s.Fatalf("undelivered evidence: %s", ref)
		}
	}
	return d
}
func jsonString(v any) string { raw, _ := json.Marshal(v); return string(raw) }

func TestConflictOutsideRecall(t *testing.T) {
	s := example(t)
	typ := switchType(s)
	yes := s.source("打印", "KEY_345 操作说明\n\n"+factBlock(switchClaim("$page", "春季", "开")+","+switchClaim("$page", "稳定", "开")), typ, nil)
	s.refresh("succeeded")
	page := s.read("settings/打印.md")
	if page.TopicId == "" {
		t.Fatal("no topic")
	}
	q := switchRequest(page.TopicId, "稳定")
	q.Query, q.SourceId = "KEY_345", yes.ID.String()
	s.decision(q, "certain", "开")
	no := s.source("答疑", factBlock(switchClaim(page.TopicId, "稳定", "关")+","+switchClaim(page.TopicId, "试用", "关")), nil, nil)
	_, _, err := s.work.Sync(s.Context(), no.ID.String(), false)
	checkCall(t, err)
	d := s.decision(q, "conflict", "")
	if len(d.Alternatives) != 1 || d.Alternatives[0].Value != "开" {
		s.Fatal("source filter leaked another alternative", d)
	}
	s.decision(switchRequest(page.TopicId, "春季"), "certain", "开")
	s.decision(switchRequest(page.TopicId, "试用"), "unavailable", "")
	s.refresh("succeeded")
	q.SourceId = ""
	if d = s.decision(q, "conflict", ""); len(d.Alternatives) != 2 {
		s.Fatal(d)
	}
	s.decision(switchRequest(page.TopicId, "试用"), "certain", "关")
	current := s.read(page.PageKey)
	statuses := map[string]string{}
	for _, e := range current.Entries {
		for _, f := range e.Facts {
			statuses[f.Key.Primary.Text] = f.Status
		}
	}
	if statuses["稳定"] != "conflict" || statuses["试用"] != "certain" || statuses["春季"] != "certain" {
		s.Fatal(statuses)
	}
	checkCall(t, s.work.DeleteSource(s.Context(), no.ID))
	s.decision(q, "certain", "开")
	s.decision(switchRequest(page.TopicId, "试用"), "unknown", "")
}

func TestExactScopeAndIdentity(t *testing.T) {
	s := example(t)
	typ := switchType(s)
	tuple := func(region, plan string) string {
		return fmt.Sprintf(`{"topic_id":"$page","owner_id":"$topic","question_id":"edition","primary":{"kind":"none"},"axes":[{"id":"region","value":%q},{"id":"plan","value":%q}],"value":"有效"}`, region, plan)
	}
	s.source("报表", factBlock(tuple("华东", "金卡")+","+tuple("华西", "银卡")+","+switchClaim("$page", "6.1.4+", "开")), typ, nil)
	s.source("分析", "第二个对象", typ, nil)
	s.refresh("succeeded")
	id := s.read("settings/报表.md").TopicId
	other := s.read("settings/分析.md").TopicId
	s.decision(switchRequest(id, "6.1.4+"), "certain", "开")
	s.decision(switchRequest(id, "7.0"), "unknown", "")
	s.decision(switchRequest(other, "6.1.4+"), "unknown", "")
	q := switchRequest(id, "6.1.4+")
	q.Fact.OwnerId = other
	s.decision(q, "incomplete", "")
	a, b := &retrieval.Dimension{Id: "plan", Value: "金卡"}, &retrieval.Dimension{Id: "region", Value: "华东"}
	q.Fact = &retrieval.FactSelector{TopicId: id, OwnerId: id, QuestionId: "edition", Axes: []*retrieval.Dimension{a, b}}
	s.decision(q, "incomplete", "")
	q.Fact.Primary = &retrieval.Point{Kind: "none"}
	s.decision(q, "certain", "有效")
	for _, axes := range [][]*retrieval.Dimension{{a}, {a, b, b}, {b, a, {Id: "extra", Value: "x"}}, {b, nil}} {
		q.Fact.Axes = axes
		s.decision(q, "incomplete", "")
	}
	q.Fact.Axes = []*retrieval.Dimension{b, {Id: "plan", Value: "银卡"}}
	s.decision(q, "unknown", "")
}

func TestWholeWitnessBudgetAndFreshness(t *testing.T) {
	s := example(t)
	typ := switchType(s)
	claim := switchClaim("$page", "R24", "开")
	body := "原始依据\n\n" + factBlock(claim[:len(claim)-1]+`,"requires":["p1"]}`)
	doc := s.source("指南", body, typ, nil)
	s.refresh("succeeded")
	page := s.read("settings/指南.md")
	q := switchRequest(page.TopicId, "R24")
	q.EvidenceBudget = 1
	s.decision(q, "unavailable", "")
	q.EvidenceBudget = 2
	if d := s.decision(q, "certain", "开"); len(d.Evidence) != 2 {
		s.Fatal(d)
	}
	other := s.source("其他依据", factBlock(switchClaim(page.TopicId, "R24", "开")), nil, nil)
	_, _, err := s.work.Sync(s.Context(), other.ID.String(), false)
	checkCall(t, err)
	q.EvidenceBudget = 1
	s.decision(q, "unavailable", "")
	s.refresh("succeeded")
	s.decision(q, "certain", "开")
	checkCall(t, s.work.DeleteSource(s.Context(), other.ID))
	s.decision(q, "unavailable", "")
	q.EvidenceBudget = 2
	s.decision(q, "certain", "开")
	doc.Config["content"] = body + "\n\n新增说明"
	s.saveAndSync(doc)
	// A new observation with identical text cannot reuse a previous witness.
	if d := s.query(q).Decision; d.Status == "certain" || d.Value != "" {
		s.Fatal(d)
	}
	s.refresh("succeeded")
	s.decision(q, "certain", "开")
}

func TestSelectorCannotIgnoreFilters(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	q.NodeType = "settings"
	q.Conditions = map[string]string{"label": "R2"}
	q.Subject = "打印"
	s.decision(q, "certain", "开")
	q.NodeType = "elsewhere"
	s.decision(q, "incomplete", "")
	q.NodeType = ""
	q.Subject = "其他"
	s.decision(q, "incomplete", "")
	q.Subject = id
	q.Conditions["label"] = "r2"
	s.decision(q, "incomplete", "")
	q.Conditions = map[string]string{"region": "华东"}
	s.decision(q, "incomplete", "")
	// A coincidentally identical value on a different field is not evidence.
	q.Conditions = map[string]string{"edition": "R2"}
	s.decision(q, "incomplete", "")
	q.Conditions["edition"] = "R21"
	s.decision(q, "incomplete", "")
	q.Conditions = nil
	q.Filters = map[string]string{"label": "R2", "plan": "other"}
	s.decision(q, "incomplete", "")
	delete(q.Filters, "plan")
	s.decision(q, "certain", "开")
}

func TestTypedSearchReturnsOnlyCitedSteps(t *testing.T) {
	s := example(t)
	typ := switchType(s)
	stmt := switchClaim("$page", "R2", "开")
	stmt = stmt[:len(stmt)-1] + `,"requires":["p1"]}`
	s.source("启动", "AA_3111 通用入口\n\nAA_3111 另一款应用\n\n"+factBlock(stmt), typ, nil)
	s.source("关联", "AA_3111 不同主题", typ, nil)
	s.refresh("succeeded")
	q := switchRequest(s.read("settings/启动.md").TopicId, "R2")
	q.TopK = 20
	q.Query = "AA_3111"
	want := s.decision(q, "certain", "开")
	if len(want.Evidence) != 2 {
		t.Fatal(want)
	}
	got := s.query(q)
	hits := append(got.WikiHits, got.RawHits...)
	if len(hits) == 0 || len(got.ResolvedSources) != 1 {
		t.Fatal(jsonString(got))
	}
	for _, hit := range hits {
		if hit.Snippet != "AA_3111 通用入口" {
			t.Fatal("unrelated step", hit)
		}
	}
	q.EvidenceBudget = 1
	hidden := s.query(q)
	if hidden.Decision.Status != "unavailable" || len(hidden.ResolvedAssets)+len(hidden.WikiHits)+len(hidden.RawHits) != 0 {
		t.Fatal("incomplete group became an answer", hidden)
	}
}
