package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

func (s scenario) textQuestion() (*domain.MetaSchema, *domain.Source, string) {
	s.Helper()
	typ := switchType(s)
	doc := s.source("打印", factBlock(switchClaim("$page", "R2", "开")), typ, nil)
	s.refresh("succeeded")
	return typ, doc, s.read("settings/打印.md").TopicId
}

func TestPendingUnionSurvivesPublication(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	s.decision(q, "certain", "开")
	// Two documents from one source share the same timestamp. A third
	// belongs to an independent root. This is persisted ingestion state.
	type task struct{ src, doc, attempt string }
	tasks := []task{{"feed", "a", "first"}, {"feed", "b", "first"}, {"site", "a", "second"}}
	for _, task := range tasks {
		checkCall(t, s.Q(t.Context()).OpenObligation(t.Context(), queries.OpenObligationParams{
			SpaceID: s.space, SourceID: task.src, DocumentID: task.doc,
			Revision: "same stamp", Attempt: task.attempt,
			TopicID: id, Detail: "待解析",
		}))
	}
	closeOne := func(k task) {
		checkCall(t, s.Q(t.Context()).CloseObligation(t.Context(), queries.CloseObligationParams{
			SpaceID: s.space, SourceID: k.src, DocumentID: k.doc,
			Revision: "same stamp", Attempt: k.attempt,
			TopicID: id,
		}))
	}
	closeOne(task{"feed", "a", "older"})
	closeOne(tasks[0])
	closeOne(tasks[0])
	s.decision(q, "pending", "")
	closeOne(tasks[1])
	s.decision(q, "pending", "")
	s.refresh("succeeded")
	closeOne(tasks[2])
	s.decision(q, "pending", "")
	s.refresh("succeeded")
	s.decision(q, "certain", "开")
}

func TestNewUnparsedSourceHoldsSpace(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	source, err := s.createSource(t.Context(), &domain.Source{SpaceId: s.space, Name: "新材料", SourceType: "markdown", Config: map[string]string{"content": "增加说明"}})
	checkCall(t, err)
	s.decision(q, "pending", "")
	_, _, err = s.work.Sync(t.Context(), source.ID.String(), false)
	checkCall(t, err)
	s.decision(q, "certain", "开")
	source.Config["content"] = factBlock(`{"question_id":"switch","topic_id":"bad","topic_id":"other","owner_id":"$topic","primary":{"kind":"text","text":"R2"},"value":"关"}`)
	s.saveAndSync(source)
	s.decision(q, "pending", "")
	s.refresh("failed")
	s.decision(q, "pending", "")
	source.Config["content"] = factBlock(switchClaim(id, "R2", "关"))
	s.saveAndSync(source)
	s.decision(q, "conflict", "")
}

func TestOmissionCannotResolveAConflict(t *testing.T) {
	s := example(t)
	model, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	rival := s.source("补充说明", factBlock(switchClaim(id, "R2", "关")), nil, nil)
	s.refresh("succeeded")
	s.decision(q, "conflict", "")
	model.Questions = append(model.Questions[:len(model.Questions)-1], []byte(`,{"id":"other","label":"无关问题","primary_kind":"none"}]`)...)
	s.schema(model)
	s.refresh("succeeded")
	s.decision(q, "conflict", "")
	// Simulate a faulty migration that "forgot" the old counterexample.
	_, err := s.db.ExecContext(t.Context(), "UPDATE source_declarations SET payload='[]' WHERE source_id=?", rival.ID.String())
	checkCall(t, err)
	s.decision(q, "pending", "")
	s.refresh("failed")
	s.decision(q, "pending", "")
}

func TestManualFeedbackIsNotAuthority(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	page := s.read("settings/打印.md")
	r := &wiki.ReviewEntryRequest{SpaceId: s.space, PageKey: page.PageKey, PageVersion: page.Version, EntryId: page.Entries[0].Id, Reason: "人工确认", Decision: "verified"}
	if _, err := s.work.ReviewEntry(t.Context(), r); err == nil {
		t.Fatal("manual certification")
	}
	s.review(page, 0, "questioned")
	var stored string
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT entries FROM wiki_pages WHERE id=?", page.Id).Scan(&stored))
	if strings.Contains(stored, `"facts"`) || strings.Contains(stored, `"certain"`) {
		t.Fatal("decision persisted as a second source of truth")
	}
	s.decision(switchRequest(id, "R2"), "certain", "开")
	s.decision(switchRequest(id, "R3"), "unknown", "")
}

func branchModel(s scenario) (*domain.MetaSchema, string) {
	s.Helper()
	model := s.schema(&domain.MetaSchema{Title: "软件", SchemaKey: "tools"})
	s.source("报表", "报表服务", model, nil)
	s.refresh("succeeded")
	topic := s.read("tools/报表.md").TopicId
	set := ownerSet(topic, 1, "6.1.4", "6.1.8", "7.0")
	set.Branches = append(set.Branches, &meta.OrderedBranch{Id: "maint", Label: "维护", Revision: 1, Members: []*meta.OrderedMember{{Id: "id-6.1.8", Label: "6.1.8"}}})
	model.OrderedSets = encodeSchema(s.T, []*meta.OrderedSet{set})
	model.Properties = json.RawMessage(`[{"key":"series","value_type":"ordered_set","ordered_set_id":"grades"}]`)
	model.Questions = json.RawMessage(`[{"id":"capability","label":"导出","primary_kind":"member","primary_field":"series","ordered_set_id":"grades"}]`)
	model = s.schema(model)
	s.refresh("succeeded")
	return model, topic
}

func memberRequest(id, branch, member string, rev int32) *retrieval.SearchKnowledgeRequest {
	p := &retrieval.Point{Kind: "member", SetId: "grades", BranchId: branch, Revision: rev, MemberId: "id-" + member}
	return &retrieval.SearchKnowledgeRequest{Fact: &retrieval.FactSelector{TopicId: id, OwnerId: id, QuestionId: "capability", Primary: p}}
}

func rangeClaim(topic, lo, hi, mode, value string) string {
	end := func(name, op string) *meta.RangeBound {
		return &meta.RangeBound{OwnerId: topic, SetId: "grades", BranchId: "main", MemberId: "id-" + name, Revision: 1, Mode: op}
	}
	r := &meta.OrderedRange{OwnerId: topic, SetId: "grades", BranchId: "main", Revision: 1, Lower: end(lo, "closed"), Upper: end(hi, mode)}
	return factBlock(fmt.Sprintf(`{"topic_id":%q,"question_id":"capability","owner_id":"$topic","ranges":[%s],"value":%q}`, topic, jsonString(r), value))
}

func TestRangeOverlapAndWithdrawal(t *testing.T) {
	s := example(t)
	_, id := branchModel(s)
	s.source("功能声明", rangeClaim(id, "6.1.4", "7.0", "open", "支持"), nil, nil)
	no := s.source("补充声明", rangeClaim(id, "6.1.8", "7.0", "closed", "不支持"), nil, nil)
	s.refresh("succeeded")
	s.decision(memberRequest(id, "main", "6.1.4", 1), "certain", "支持")
	s.decision(memberRequest(id, "main", "6.1.8", 1), "conflict", "")
	s.decision(memberRequest(id, "main", "7.0", 1), "certain", "不支持")
	s.decision(memberRequest(id, "maint", "6.1.8", 1), "unknown", "")
	s.decision(memberRequest(id, "main", "6.1.5", 1), "incomplete", "")
	checkCall(t, s.deleteSource(t.Context(), no.ID))
	s.decision(memberRequest(id, "main", "7.0", 1), "unknown", "")
	s.decision(memberRequest(id, "main", "6.1.8", 1), "certain", "支持")
}

func TestRebasedClaimKeepsOriginalMembers(t *testing.T) {
	s := example(t)
	model, id := branchModel(s)
	s.source("原件", rangeClaim(id, "6.1.4", "7.0", "open", "支持"), nil, nil)
	s.refresh("succeeded")
	var defs []*meta.OrderedSet
	checkCall(t, json.Unmarshal(model.OrderedSets, &defs))
	update := func(rev int32, labels ...string) {
		defs[0].Branches[0] = ownerSet(id, rev, labels...).Branches[0]
		model.OrderedSets = encodeSchema(t, defs)
		model.CoverageReview = ""
		model = s.schema(model)
		s.refresh("failed")
		model = approval(s, model)
		s.refresh("succeeded")
	}
	update(2, "6.1.4", "6.1.5", "6.1.8", "7.0")
	s.decision(memberRequest(id, "main", "6.1.5", 2), "unknown", "")
	s.decision(memberRequest(id, "main", "6.1.8", 1), "incomplete", "")
	update(3, "6.1.4", "6.1.5", "6.1.7", "6.1.8", "7.0")
	s.decision(memberRequest(id, "main", "6.1.5", 3), "unknown", "")
	s.decision(memberRequest(id, "main", "6.1.7", 3), "unknown", "")
	s.decision(memberRequest(id, "main", "6.1.8", 3), "certain", "支持")
}

func TestMemberCannotBecomeLabel(t *testing.T) {
	s := example(t)
	_, id := branchModel(s)
	s.source("指南", rangeClaim(id, "6.1.4", "7.0", "open", "支持"), nil, nil)
	s.refresh("succeeded")
	ask := memberRequest(id, "main", "6.1.8", 1)
	s.decision(ask, "certain", "支持")
	doc := s.source("答疑", factBlock(fmt.Sprintf(`{"topic_id":%q,"question_id":"capability","owner_id":"$topic","primary":{"kind":"text","text":"6.1.8"},"value":"不支持"}`, id)), nil, nil)
	_, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)
	s.decision(ask, "pending", "")
	s.refresh("failed")
	s.decision(ask, "pending", "")
}

// The selector binds the claim to a particular owner. The list and the
// relation are part of the witness, including when a second list agrees.
func TestDynamicWitnessNeedsOwnerAndMembership(t *testing.T) {
	s := example(t)
	entity := s.schema(&domain.MetaSchema{Title: "平台", SchemaKey: "platforms", Properties: json.RawMessage(`[{"key":"labels","value_type":"text","multiple":true,"required":true}]`)})
	guide := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guide", Properties: json.RawMessage(fmt.Sprintf(`[{"key":"item","value_type":"relation","target_type":%q,"required":true},{"key":"series","value_type":"text","ref_relation_prop":"item.labels","value_policy":"strict"}]`, entity.ID.String())),
		Questions: json.RawMessage(`[{"id":"switch","label":"开关状态","primary_kind":"text","primary_field":"series","owner_relation":"item"}]`)})
	add := func(name string) *domain.Source {
		return s.source(name, "原始登记", entity, map[string]string{"topic": "A", "@values": `{"labels":["春季","秋季"]}`})
	}
	first := add("发行说明")
	second := add("清单")
	s.refresh("succeeded")
	owner := s.read("platforms/a.md").TopicId
	claim := strings.Replace(switchClaim("$page", "春季", "开"), "$topic", owner, 1)
	doc := s.source("启用", factBlock(claim), guide, map[string]string{"item": "A", "series": "春季"})
	s.refresh("succeeded")
	q := switchRequest(s.read("guide/启用.md").TopicId, "春季")
	q.Fact.OwnerId = owner
	q.EvidenceBudget = 2
	s.decision(q, "unavailable", "")
	q.EvidenceBudget = 3
	verify := func() *domain.Source {
		t.Helper()
		d := s.decision(q, "certain", "开")
		if len(d.Evidence) != 3 || !strings.HasPrefix(d.Evidence[0], doc.ID.String()+"@") || !strings.HasSuffix(d.Evidence[1], "#field/item") || !strings.HasSuffix(d.Evidence[2], "#field/labels") {
			t.Fatal(d)
		}
		if strings.HasPrefix(d.Evidence[2], first.ID.String()+"@") {
			return first
		}
		if strings.HasPrefix(d.Evidence[2], second.ID.String()+"@") {
			return second
		}
		t.Fatal("unrecognised catalogue", d)
		return nil
	}
	withdrawn := verify()
	checkCall(t, s.deleteSource(t.Context(), withdrawn.ID))
	other := verify()
	if other.ID == withdrawn.ID {
		t.Fatal("withdrawn owner observation in witness")
	}
	other.Config["@values"] = `{"labels":["秋季"]}`
	s.saveAndSync(other)
	s.decision(q, "pending", "")
	s.refresh("failed")
	s.decision(q, "pending", "")
	other.Config["@values"] = `{"labels":["春季","秋季"]}`
	s.saveAndSync(other)
	if d := s.query(q).Decision; d.Status == "certain" || len(d.Evidence) > 0 {
		t.Fatal("grant re-used across changed owner revision", d)
	}
	s.refresh("succeeded")
	verify()
}

func TestScalarCannotHaveMultipleObservations(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "服务", SchemaKey: "svc", Properties: json.RawMessage(`[{"key":"department","value_type":"text","required":true}]`)})
	s.source("清单", "原始清单", kind, map[string]string{"topic": "A", "department": "华东"})
	s.refresh("succeeded")
	another := s.source("清单二", "变动清单", kind, map[string]string{"topic": "A", "department": "华南"})
	s.refresh("failed")
	if got := s.read("svc/a.md").Attributes["department"]; got != "华东" {
		t.Fatal("invalid candidate published", got)
	}
	delete(another.Config, "department")
	another.Config["@values"] = `{"department":["华东","华南"]}`
	s.saveAndSync(another)
	s.refresh("failed")
	another.Config["@values"] = `{"department":["华东"]}`
	another.Config["@rules"] = `{"department":"literal","department":"literal"}`
	s.saveAndSync(another)
	s.refresh("failed")
	delete(another.Config, "@rules")
	s.saveAndSync(another)
	s.refresh("succeeded")
}
