package integration

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func encodeSchema(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	checkCall(t, err)
	return data
}
func ownerSet(owner string, rev int32, labels ...string) *meta.OrderedSet {
	b := &meta.OrderedBranch{Id: "main", Label: "主线", Revision: rev}
	for _, label := range labels {
		b.Members = append(b.Members, &meta.OrderedMember{Id: "id-" + label, Label: label})
	}
	return &meta.OrderedSet{Id: "grades", Label: "等级", OwnerId: owner, Branches: []*meta.OrderedBranch{b}}
}
func gradeProperty(owner string, rev int32, rel string) *meta.PropertyDef {
	end := func(label string) *meta.RangeBound {
		return &meta.RangeBound{Mode: "closed", OwnerId: owner, SetId: "grades", BranchId: "main", Revision: rev, MemberId: "id-" + label}
	}
	r := &meta.OrderedRange{OwnerId: owner, SetId: "grades", BranchId: "main", Revision: rev, Lower: end("银卡"), Upper: end("金卡")}
	return &meta.PropertyDef{Key: "levels", Label: "适用等级", ValueType: "range", OwnerRelation: rel, OrderedSetId: "grades", Ranges: []*meta.OrderedRange{r}}
}
func approval(s scenario, item *domain.MetaSchema) *domain.MetaSchema {
	s.Helper()
	for _, change := range s.inspect().Pending {
		if change.SchemaId != item.ID.String() {
			continue
		}
		if change.CoverageToken == "" || !change.ReviewRequired || len(change.BlockedBy) > 0 {
			s.Fatalf("no review available: %+v", change)
		}
		item.CoverageReview = change.CoverageToken
		return s.schema(item)
	}
	s.Fatal("missing review")
	return nil
}

func TestBlueprintOrderedProjectionAndReview(t *testing.T) {
	s := example(t)
	plan := s.schema(&domain.MetaSchema{Title: "权益", SchemaKey: "benefits"})
	s.source("周末卡", "周末可享折扣。", plan, nil)
	s.refresh("succeeded")
	page := s.read("benefits/周末卡.md")
	owner := page.TopicId
	if owner == "" {
		t.Fatal("missing stable owner")
	}
	plan.OrderedSets = encodeSchema(t, []*meta.OrderedSet{ownerSet(owner, 1, "银卡", "金卡")})
	plan.Properties = encodeSchema(t, []*meta.PropertyDef{gradeProperty(owner, 1, "")})
	plan.Questions = encodeSchema(t, []*meta.QuestionDef{{Id: "discount", Label: "享受折扣", PrimaryKind: "member", PrimaryField: "levels", OrderedSetId: "grades"}})
	plan = s.schema(plan)
	s.refresh("succeeded")
	report := s.inspect()
	if len(report.Pending) > 0 || len(report.Published) != 1 || len(report.Published[0].Questions) != 1 {
		t.Fatalf("not a clean publication %+v", report)
	}
	next := *report.Published[0]
	next.OrderedSets = []*meta.OrderedSet{ownerSet(owner, 2, "银卡", "银卡 Plus", "金卡")}
	next.Properties = []*meta.PropertyDef{gradeProperty(owner, 2, "")}
	preview, err := s.work.PreviewEvolution(t.Context(), &meta.PreviewEvolutionRequest{
		SpaceId: s.space, Proposed: &next, SampleQuestionId: "discount", SampleOwnerId: owner,
		SamplePoint: &meta.Point{Kind: "member", SetId: "grades", BranchId: "main", Revision: 2, MemberId: "id-银卡 Plus"},
	})
	checkCall(t, err)
	if preview.CoverageToken == "" || !preview.ReviewRequired || len(preview.CoveredPoints) != 3 || len(preview.BlockedBy) > 0 {
		t.Fatalf("preview %+v", preview)
	}
	plan.OrderedSets = encodeSchema(t, next.OrderedSets)
	plan.Properties = encodeSchema(t, next.Properties)
	plan = s.schema(plan)
	s.refresh("failed")
	if s.inspect().Published[0].OrderedSets[0].Branches[0].Revision != 1 || s.read(page.PageKey).TopicId != owner {
		t.Fatal("unreviewed changes leaked")
	}
	plan = approval(s, plan)
	if s.inspect().Pending[0].ReviewRequired {
		t.Fatal("review lost on save")
	}
	s.refresh("succeeded")
	if len(s.inspect().Pending) != 0 || s.inspect().Published[0].OrderedSets[0].Branches[0].Revision != 2 {
		t.Fatal("reviewed changes did not publish")
	}
	plan.Questions = json.RawMessage("[]")
	plan.CoverageReview = ""
	plan = s.schema(plan)
	s.refresh("succeeded")
	plan.Questions = encodeSchema(t, next.Questions)
	if _, err = s.updateMetaSchema(t.Context(), plan); err == nil || !strings.Contains(err.Error(), "退役") {
		t.Fatal("retired question was reused", err)
	}
}

func TestBlueprintOrderDependsOnAnotherType(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "会员卡", SchemaKey: "membership"})
	s.source("周末卡", "周末卡使用须知", product, nil)
	s.refresh("succeeded")
	owner := s.read("membership/周末卡.md").TopicId
	product.OrderedSets = encodeSchema(t, []*meta.OrderedSet{ownerSet(owner, 1, "银卡", "金卡")})
	product = s.schema(product)
	link := &meta.PropertyDef{Key: "product", Label: "所属产品", ValueType: "relation", TargetType: product.ID.String(), Required: true}
	guide := s.schema(&domain.MetaSchema{Title: "如何使用", SchemaKey: "guides",
		Properties: encodeSchema(t, []*meta.PropertyDef{link, gradeProperty(owner, 1, "product")})})
	s.source("使用指南", "需要出示有效凭证", guide, map[string]string{"product": "周末卡"})
	s.refresh("succeeded")
	product.OrderedSets = encodeSchema(t, []*meta.OrderedSet{ownerSet(owner, 2, "银卡", "新卡", "金卡")})
	product = s.schema(product)
	pending := s.inspect().Pending
	if len(pending) != 2 || !slices.ContainsFunc(pending, func(c *meta.SchemaChange) bool {
		return c.SchemaId == guide.ID.String() && len(c.BlockedBy) > 0
	}) {
		t.Fatal("old dependent interval has to remain visible", pending)
	}
	s.refresh("failed")
	guide.Properties = encodeSchema(t, []*meta.PropertyDef{link, gradeProperty(owner, 2, "product")})
	guide = s.schema(guide)
	product = approval(s, product)
	guide = approval(s, guide)
	if guide.CoverageReview == product.CoverageReview {
		t.Fatal("review must bind the editing context")
	}
	s.refresh("succeeded")
	if len(s.inspect().Pending) > 0 || s.read("guides/使用指南.md").Attributes["product"] != "membership/周末卡.md" {
		t.Fatal("publish did not preserve actual relationship")
	}
}

func TestBlueprintQuestionDefaultSurvivesWithdrawalAndArchive(t *testing.T) {
	s := example(t)
	model := s.schema(&domain.MetaSchema{Title: "设备", SchemaKey: "units",
		Questions: json.RawMessage(`[{"id":"availability","label":"能否启用","primary_kind":"none"}]`)})
	var questions []*meta.QuestionDef
	checkCall(t, json.Unmarshal(model.Questions, &questions))
	if len(questions) != 1 || questions[0].Meaning != "" {
		t.Fatal("draft default frozen on first save")
	}
	const meaning = "是否已停用？"
	questions[0].Label = meaning
	model.Questions = encodeSchema(t, questions)
	model = s.schema(model)
	raw := s.source("打印机", "打印机说明", model, nil)
	s.refresh("succeeded")
	check := func() {
		t.Helper()
		report := s.inspect()
		if len(report.Published) != 1 || len(report.Published[0].Questions) != 1 || report.Published[0].Questions[0].Meaning != meaning {
			t.Fatalf("lost the first published wording: %+v", report.Published)
		}
	}
	check()
	questions[0].Label = "状态"
	model.Questions = encodeSchema(t, questions)
	model = s.schema(model)
	s.refresh("succeeded")
	checkCall(t, s.deleteSource(t.Context(), raw.ID))
	check()
	checkCall(t, s.retire(model, "archive", ""))
	s.refresh("succeeded")
	var payload string
	checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT definition FROM retired_types WHERE space_id=? AND schema_id=?`, s.space, model.ID.String()).Scan(&payload))
	var archived meta.MetaSchema
	checkCall(t, json.Unmarshal([]byte(payload), &archived))
	if len(archived.Questions) != 1 || archived.Questions[0].Label != "状态" || archived.Questions[0].Meaning != meaning {
		t.Fatalf("archive discarded the original meaning: %+v", archived.Questions)
	}
}

func TestBlueprintQuestionMeaning(t *testing.T) {
	s := example(t)
	model, _, id := s.textQuestion()
	request := switchRequest(id, "R2")
	before := s.decision(request, "certain", "开")
	if before.QuestionMeaning != "开关状态" {
		t.Fatal("missing original meaning", before)
	}
	var forms []*meta.QuestionDef
	checkCall(t, json.Unmarshal(model.Questions, &forms))
	first := forms[0]
	first.Label, first.Meaning = "简写", ""
	model.Questions = encodeSchema(t, forms)
	model = s.schema(model)
	s.refresh("succeeded")
	after := s.decision(request, "certain", "开")
	if after.QuestionLabel != "简写" || after.QuestionMeaning != before.QuestionMeaning {
		t.Fatal("meaning changed on display rename", after)
	}
	first.Meaning = "是否要求停用"
	model.Questions = encodeSchema(t, forms)
	if _, err := s.updateMetaSchema(t.Context(), model); err == nil || !strings.Contains(err.Error(), "含义") {
		t.Fatalf("changed meaning accepted %v", err)
	}
	// Replacing the ID is allowed only as a draft. An active declaration
	// referring to the old question still has to be accounted for.
	first.Id = "new-switch"
	model.Questions = encodeSchema(t, forms)
	s.schema(model)
	s.refresh("failed")
	state := s.inspect()
	if len(state.Pending) == 0 || state.Published[0].Questions[0].Id != "switch" {
		t.Fatal("active declaration silently dropped")
	}
	s.decision(request, "certain", "开")
}

func TestBlueprintStrictEnumRechecksDeclaredKeys(t *testing.T) {
	s := example(t)
	model, _, id := s.textQuestion()
	var fields []*meta.PropertyDef
	checkCall(t, json.Unmarshal(model.Properties, &fields))
	f := fields[0]
	f.ValuePolicy, f.Options = "strict", "R1"
	model.Properties = encodeSchema(t, fields)
	model = s.schema(model)
	s.refresh("failed")
	if s.inspect().Published[0].Properties[0].Options != "" {
		t.Fatal("incompatible enum published")
	}
	f.Options = "R1\nR2"
	model.Properties = encodeSchema(t, fields)
	s.schema(model)
	s.refresh("succeeded")
	s.decision(switchRequest(id, "R2"), "certain", "开")
}

func TestBlueprintExactFacetAndTypedValues(t *testing.T) {
	s := example(t)
	product := s.schema(&domain.MetaSchema{Title: "产品", SchemaKey: "catalog",
		Properties: json.RawMessage(`[{"key":"tags","label":"标签","value_type":"text","multiple":true,"value_policy":"strict","options":"6.1.4+\n06,LTS\n06\nLTS"}]`)})
	s.source("甲", "产品甲", product, map[string]string{"@values": `{"tags":"06,LTS"}`})
	s.source("乙", "产品乙", product, map[string]string{"@values": `{"tags":["06","LTS","6.1.4+"]}`})
	s.refresh("succeeded")
	for value, want := range map[string]string{"06,LTS": "甲", "06": "乙", "6.1.4+": "乙", "6.1.8": "", "lts": ""} {
		result, err := s.work.BrowseDirectory(t.Context(), &wiki.BrowseDirectoryRequest{
			SpaceId: s.space, NodeType: product.ID.String(), Filters: map[string]string{"tags": value},
		})
		checkCall(t, err)
		if want == "" && len(result.Items) != 0 || want != "" && (len(result.Items) != 1 || result.Items[0].Title != want) {
			t.Fatalf("facet %q gave %+v", value, result.Items)
		}
	}
}

func previewBlueprintMerge(s scenario, from, to *domain.MetaSchema) *meta.SchemaChange {
	s.Helper()
	report, err := s.work.PreviewEvolution(s.Context(), &meta.PreviewEvolutionRequest{
		SpaceId: s.space, Proposed: &meta.MetaSchema{Id: from.ID.String()}, Retirement: "merge", TargetId: to.ID.String(),
	})
	checkCall(s.T, err)
	return report
}

func TestBlueprintMergeConflictingTopicsRejectedBeforeSave(t *testing.T) {
	for _, topic := range []string{"云服务", "Cloud"} {
		t.Run(topic, func(t *testing.T) {
			s := example(t)
			from := s.schema(&domain.MetaSchema{Title: "旧", SchemaKey: "before"})
			to := s.schema(&domain.MetaSchema{Title: "新", SchemaKey: "after", InstancePolicy: "strict", InstanceList: "云服务|Cloud"})
			s.source("甲", "旧描述", from, map[string]string{"topic": topic})
			s.source("乙", "独立记录", to, map[string]string{"topic": "云服务"})
			s.refresh("succeeded")
			oldKey := "before/" + strings.ToLower(topic) + ".md"
			oldID := s.read(oldKey).TopicId
			otherID := s.read("after/云服务.md").TopicId
			if oldID == otherID || oldID == "" || otherID == "" {
				t.Fatal("fixtures must be two registered topics")
			}
			report := previewBlueprintMerge(s, from, to)
			if len(report.BlockedBy) == 0 || !strings.Contains(strings.Join(report.BlockedBy, " "), "消歧") {
				t.Fatalf("merge silently replaced another subject %+v", report)
			}
			if !slices.Equal(report.ExitingPageKeys, []string{oldKey}) || !slices.Equal(report.ReviewPageKeys, []string{"after/云服务.md", oldKey}) {
				t.Fatalf("unexplained merge impact %+v", report)
			}
			if s.retire(from, "merge", to.ID.String()) == nil {
				t.Fatal("conflicting merge accepted")
			}
			if len(s.inspect().Pending) != 0 || s.read(oldKey).TopicId != oldID || s.read("after/云服务.md").TopicId != otherID {
				t.Fatal("a rejected preview changed the target or the publication")
			}
		})
	}
}

func TestBlueprintMergeHomonymousTitlesKeepTheirIDs(t *testing.T) {
	s := example(t)
	from := s.schema(&domain.MetaSchema{Title: "原类型", SchemaKey: "before"})
	to := s.schema(&domain.MetaSchema{Title: "目标类型", SchemaKey: "after"})
	s.source("同名", "旧说明", from, nil)
	s.source("同名", "新说明", to, nil)
	s.refresh("succeeded")
	first, second := s.read("before/同名.md"), s.read("after/同名.md")
	report := previewBlueprintMerge(s, from, to)
	if len(report.BlockedBy) != 0 || len(report.ExitingPageKeys) != 1 || len(report.ReviewPageKeys) != 2 {
		t.Fatalf("display titles were treated as business identities %+v", report)
	}
	checkCall(t, s.retire(from, "merge", to.ID.String()))
	s.refresh("succeeded")
	if first.TopicId == second.TopicId || s.read(first.PageKey).TopicId != first.TopicId || s.read(second.PageKey).TopicId != second.TopicId {
		t.Fatal("topic identity did not survive merge")
	}
}

func TestBlueprintMergeRechecksMigratingOrdersAndOriginalFacts(t *testing.T) {
	s := example(t)
	from, owner := branchModel(s)
	to := s.schema(&domain.MetaSchema{Title: "新产品", SchemaKey: "products"})
	s.source("原始说明", rangeClaim(owner, "6.1.4", "7.0", "open", "支持"), nil, nil)
	s.refresh("succeeded")
	checkCall(t, s.retire(from, "merge", to.ID.String()))
	if !slices.ContainsFunc(s.inspect().Pending, func(c *meta.SchemaChange) bool { return c.SchemaId == to.ID.String() && c.ReviewRequired }) {
		t.Fatal("unchanged destination did not show the incoming review")
	}
	var sets []*meta.OrderedSet
	checkCall(t, json.Unmarshal(from.OrderedSets, &sets))
	sets[0].Branches[0] = ownerSet(owner, 2, "6.1.4", "6.1.5", "6.1.8", "7.0").Branches[0]
	to.OrderedSets = encodeSchema(t, sets)
	to.Questions, to.Properties = from.Questions, from.Properties
	to = s.schema(to)
	s.refresh("failed")
	s.decision(memberRequest(owner, "main", "6.1.8", 1), "certain", "支持")
	approval(s, to)
	s.refresh("succeeded")
	if after := s.read("tools/报表.md"); after.TopicId != owner || after.PageKey != "products/报表.md" {
		t.Fatalf("migration lost the old subject %+v", after)
	}
	s.decision(memberRequest(owner, "main", "6.1.8", 2), "certain", "支持")
	s.decision(memberRequest(owner, "main", "6.1.5", 2), "unknown", "")
}
