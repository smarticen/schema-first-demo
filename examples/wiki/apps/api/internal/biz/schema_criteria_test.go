package biz

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func orderFixture(rev int32) definitions {
	members := []*meta.OrderedMember{{Id: "early", Label: "R10"}, {Id: "late", Label: "R2"}}
	if rev > 1 {
		members = slices.Insert(members, 1, &meta.OrderedMember{Id: "mid", Label: "06,LTS"})
	}
	branch := &meta.OrderedBranch{Id: "main", Label: "主线", Revision: rev, Members: members}
	set := &meta.OrderedSet{OwnerId: "product-a", Id: "collection", Label: "发行序列", Branches: []*meta.OrderedBranch{branch}}
	bound := func(member string) *meta.RangeBound {
		return &meta.RangeBound{Mode: "closed", MemberId: member, OwnerId: set.OwnerId, SetId: set.Id, BranchId: branch.Id, Revision: rev}
	}
	span := &meta.OrderedRange{OwnerId: set.OwnerId, SetId: set.Id, BranchId: branch.Id, Revision: rev, Lower: bound("early"), Upper: bound("late")}
	types := definitions{
		"product": {Id: "product", SchemaKey: "product", Title: "产品", OrderedSets: []*meta.OrderedSet{set},
			Properties: []*property{{Key: "choices", ValueType: "text", Multiple: true}}},
		"guide": {Id: "guide", SchemaKey: "guide", Title: "指南", Properties: []*property{
			{Key: "item", ValueType: "relation", TargetType: "product", Multiple: true},
			{Key: "edition", Label: "适用系列", ValueType: "range", OwnerRelation: "item", OrderedSetId: set.Id, Ranges: []*meta.OrderedRange{span}},
			{Key: "region", ValueType: "text", ValuePolicy: "strict", RefRelationProp: "item.choices"},
		}, Questions: []*meta.QuestionDef{
			{Id: "q", Label: "能否启用", PrimaryKind: "member", OwnerRelation: "item", PrimaryField: "edition", OrderedSetId: set.Id, AxisIds: []string{"region"}},
		}},
		"other": {Id: "other", SchemaKey: "other", Title: "其它"},
	}
	for _, s := range types {
		s.SpaceId = "s"
		canonicalize(s)
	}
	return types
}
func orderPlan(rev int32) *evolution {
	return &evolution{
		published: orderFixture(1), queued: orderFixture(rev),
		inputs: 7, retired: map[string]retirement{},
		topicTypes: map[string]string{"product-a": "product", "product-b": "product", "guide-a": "guide"},
		pages:      map[string][]string{"product": {"A", "B"}, "guide": {"C"}, "other": {"D"}},
	}
}
func approveDraft(e *evolution) {
	for _, change := range e.plan() {
		if target := e.queued[change.SchemaId]; target != nil {
			target.CoverageReview = change.CoverageToken
		}
	}
}

func TestCoverageReviewFreezesBothDefinitionsAndSource(t *testing.T) {
	e := orderPlan(2)
	changes := e.plan()
	if len(changes) != 2 || e.verifyCoverage() == nil {
		t.Fatalf("unconfirmed change accepted %+v", changes)
	}
	for _, change := range changes {
		if !change.ReviewRequired || change.CoverageToken == "" || len(change.BlockedBy) != 0 {
			t.Fatalf("bad preview: %+v", change)
		}
		e.queued[change.SchemaId].CoverageReview = change.CoverageToken
	}
	e.queued["product"].Version = 22
	e.queued["product"].CreatedAt = &meta.Timestamp{Seconds: 123}
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	e.inputs++
	if e.verifyCoverage() == nil {
		t.Fatal("stale source accepted")
	}
	e.inputs--
	e.queued["other"].Title = "换名"
	if e.verifyCoverage() == nil {
		t.Fatal("changed target accepted")
	}
	e.queued["other"].Title = "其它"
	e.published["other"].Hint = "旧定义已变化"
	if e.verifyCoverage() == nil {
		t.Fatal("changed publication accepted")
	}
}

func TestForeignRangeStagedButNeverPublishedStale(t *testing.T) {
	e := orderPlan(1)
	target := orderFixture(2)
	change := e.preview(target["product"], retirement{})
	if len(change.BlockedBy) != 0 || !change.ReviewRequired || change.CoverageToken != "" || change.IndirectPageCount != 2 ||
		!strings.Contains(strings.Join(change.Warnings, " "), "适用系列") {
		t.Fatalf("unsafe draft: %+v", change)
	}
	e.queued["product"] = target["product"]
	if e.verifyCoverage() == nil || len(e.queued.problems()) == 0 {
		t.Fatal("stale foreign range allowed")
	}
	pending := e.plan()
	if len(pending) != 2 || pending[0].SchemaId != "guide" || len(pending[0].BlockedBy) == 0 {
		t.Fatalf("missing visible pending dependency: %+v", pending)
	}
	if len(e.preview(e.queued["guide"], retirement{}).BlockedBy) == 0 {
		t.Fatal("allowed saving stale binding")
	}
	if len(e.preview(target["guide"], retirement{}).BlockedBy) > 0 {
		t.Fatal("cannot repair foreign range")
	}
	e.queued["guide"] = target["guide"]
	approveDraft(e)
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	if err := e.verifyOwners(e.topicTypes); err != nil {
		t.Fatal(err)
	}
	e.queued["product"].OrderedSets = nil
	if len(e.preview(e.queued["product"], retirement{}).BlockedBy) == 0 {
		t.Fatal("dangling collection saved")
	}
}

func TestStableQuestionOwnerAndRevision(t *testing.T) {
	e := orderPlan(1)
	if changes := e.plan(); len(changes) != 0 {
		t.Fatal("unexpected initial changes")
	}
	set := e.queued["product"].OrderedSets[0]
	branch := set.Branches[0]
	branch.Members[0].Label = "改名"
	if needsReview(e.published["product"], e.queued["product"]) {
		t.Fatal("rename changed identity")
	}
	branch.Revision++
	if e.verifyCoverage() == nil {
		t.Fatal("revision advanced on rename")
	}
	branch.Revision--
	branch.Members[0], branch.Members[1] = branch.Members[1], branch.Members[0]
	if e.verifyCoverage() == nil {
		t.Fatal("reordered without revision")
	}
	e = orderPlan(1)
	e.queued["guide"].Questions[0].AxisIds = nil
	if e.verifyCoverage() == nil {
		t.Fatal("same ID changed shape")
	}
	e = orderPlan(1)
	e.queued["guide"].Questions[0].Label = "新名称"
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	e.topicTypes[set.OwnerId] = "other"
	if e.verifyOwners(e.topicTypes) == nil {
		t.Fatal("wrong owner type")
	}
	if len(e.preview(e.queued["guide"], retirement{}).BlockedBy) == 0 {
		t.Fatal("wrong registered owner accepted")
	}
	delete(e.topicTypes, set.OwnerId)
	if e.verifyOwners(e.topicTypes) == nil {
		t.Fatal("unknown owner accepted at publish")
	}
}

func TestRetirementNeedsDispositionAndPreservesOwnerPaths(t *testing.T) {
	e := orderPlan(1)
	delete(e.queued, "other")
	if e.verifyCoverage() == nil || len(e.plan()[0].BlockedBy) == 0 {
		t.Fatal("silent retirement")
	}
	e.retired["other"] = retirement{strategy: "archive"}
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	product := e.queued["product"]
	all := criteriaIdentities(product)
	e.ledger.retired = map[[3]string]bool{all[len(all)-1]: true}
	if len(e.ledger.problems(product)) == 0 {
		t.Fatal("revived member")
	}
	product.OrderedSets[0].OwnerId = "product-b"
	if len(e.ledger.problems(product)) != 0 {
		t.Fatal("member in another owner blocked")
	}
	guide := e.queued["guide"]
	e.ledger.retired[criteriaIdentities(guide)[0]] = true
	if e.verifyCoverage() == nil {
		t.Fatal("revived question")
	}
	e = orderPlan(1)
	e.ledger.archived = definitions{"guide": e.published["guide"]}
	if e.verifyCoverage() == nil {
		t.Fatal("revived type")
	}

}

func TestQuestionCannotMoveToUnrelatedTopic(t *testing.T) {
	e := orderPlan(1)
	from, to := e.queued["guide"], e.queued["other"]
	to.Properties = from.Properties
	to.Questions = from.Questions
	from.Questions = nil
	if e.verifyCoverage() == nil {
		t.Fatal("unrelated topic gained question")
	}
	delete(e.queued, "guide")
	e.retired["guide"] = retirement{strategy: "merge", target: "other"}
	// The point set is unchanged, but guide.edition and guide.item are
	// type-local IDs. Binding them on other is a rebind under `5.5–5.6.
	if err := e.verifyCoverage(); err == nil || !strings.Contains(err.Error(), "待复核") {
		t.Fatalf("moved the range without checking its new binding: %v", err)
	}
	approveDraft(e)
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
}

func TestExplicitDynamicPairingAtPublicationAndDelivery(t *testing.T) {
	e := orderPlan(1)
	cat, err := newFactCatalog(e.queued, nil)
	if err != nil {
		t.Fatal(err)
	}
	cat.topics = map[string]servingTopic{
		"guide-a":   {schema: "guide", key: "G", attrs: map[string]string{"item": packChoices([]string{"A", "B"})}},
		"product-a": {schema: "product", key: "A", attrs: map[string]string{"choices": "华东"}},
		"product-b": {schema: "product", key: "B", attrs: map[string]string{"choices": "华西"}},
	}
	p := planFor("s", e)
	for id, topic := range cat.topics {
		p.current[topic.key] = &candidate{schema: e.queued[topic.schema],
			page: &domain.WikiPage{PageKey: topic.key, SchemaId: topic.schema, TopicId: id, Attributes: maps.Clone(topic.attrs)}}
	}
	guide := p.current["G"]
	guide.page.Attributes["region"] = "华东"
	if p.checkAttributes(guide) == nil {
		t.Fatal("multiple objects without pairing")
	}
	guide.page.Attributes["region"] = packRows([]attributeChoice{{Owner: "product-b", Value: "华东"}})
	if p.checkAttributes(guide) == nil {
		t.Fatal("other linked object's value accepted")
	}
	guide.page.Attributes["region"] = packRows([]attributeChoice{{Owner: "A", Value: "华东"}})
	if p.checkAttributes(guide) == nil {
		t.Fatal("a location must not stand in for a stable owner")
	}
	guide.page.Attributes["region"] = packRows([]attributeChoice{{Owner: "product-a", Value: "华东"}})
	if err = p.checkAttributes(guide); err != nil {
		t.Fatal(err)
	}
	k := factKey{Topic: "guide-a", Owner: "product-a", Question: "q",
		Primary: &meta.Point{Kind: "member", SetId: "collection", BranchId: "main", Revision: 1, MemberId: "early"},
		Axes:    []*meta.Dimension{{Id: "region", Value: "华东"}}}
	if _, err = cat.normalize(k); err != nil {
		t.Fatal(err)
	}
	if err = cat.checkQuestionValues(k); err != nil {
		t.Fatal(err)
	}
	cat.topics["product-a"].attrs["choices"] = "华北"
	if cat.checkQuestionValues(k) == nil {
		t.Fatal("withdrawn dynamic value still answered")
	}
	cat.topics["guide-a"].attrs["item"] = "B"
	if _, err = cat.normalize(k); err == nil {
		t.Fatal("owner not linked from actual topic")
	}
}

func TestQuestionDefaultIsResolvedOnTheFrozenDefinition(t *testing.T) {
	e := orderPlan(1)
	f := &meta.QuestionDef{Id: "fresh", Label: "开始日期是否明确", PrimaryKind: "none"}
	draft := &blueprint{Id: "new", Questions: []*meta.QuestionDef{f}}
	for _, name := range []string{"开始日期是否明确", "结束日期是否明确"} {
		f.Label = name
		frozen := e.published.previewDraft(draft)
		definitions{draft.Id: frozen}.inheritMeanings(e.published)
		if f.Meaning != "" || frozen.Questions[0].Meaning != name {
			t.Fatalf("save determined the default too soon: %+v", f)
		}
	}
	f.Meaning = "是否有结束日期？"
	e.published[draft.Id] = e.published.previewDraft(draft)
	renamed := &blueprint{Id: draft.Id, Questions: []*meta.QuestionDef{{Id: f.Id, Label: "日期"}}}
	e.published.previewDraft(renamed)
	if renamed.Questions[0].Meaning != f.Meaning {
		t.Fatal("a published meaning was treated as an optional draft default")
	}
}

func TestQuestionMeaningBelongsToThePublishedID(t *testing.T) {
	e := orderPlan(1)
	q := e.queued["guide"].Questions[0]
	original := q.Label
	q.Label = "新显示名称"
	e.queued.inheritMeanings(e.published)
	if q.Meaning != original {
		t.Fatal("an old client renamed the proposition", q)
	}
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	q.Meaning = "能否停用"
	if e.verifyCoverage() == nil {
		t.Fatal("published meaning changed")
	}
	q.Meaning = " "
	if len(e.preview(e.queued["guide"], retirement{}).BlockedBy) == 0 {
		t.Fatal("blank meaning accepted")
	}
	q.Meaning = ""
	q.Id = "new"
	change := e.preview(e.queued["guide"], retirement{})
	if q.Meaning != q.Label || !strings.Contains(strings.Join(change.Warnings, " "), "不能用同名问题") {
		t.Fatal("retirement hidden", change)
	}
}

func TestClassificationRejectsMalformedLocalValuesBeforeSave(t *testing.T) {
	model := orderFixture(1)["guide"]
	model.Properties = append(model.Properties,
		&property{Key: "tag", ValueType: "text", ValuePolicy: "strict", Options: "06,LTS\n001"},
		&property{Key: "date", ValueType: "date"})
	for _, row := range []map[string]string{
		{"tag": "06"}, {"tag": "1"}, {"date": "2026-02-29"}, {"date": "0000-01-01"}, {"edition": "R10"}, {"tag": packRows([]attributeChoice{{Owner: "X", Value: "001"}})},
	} {
		if validateClassifiedValues(model, row) == nil {
			t.Errorf("malformed row accepted %v", row)
		}
	}
	if err := validateClassifiedValues(model, map[string]string{"tag": "06,LTS", "date": "2024-02-29"}); err != nil {
		t.Fatal(err)
	}
}

func TestEnumComparisonIsExactAndDoesNotImplyOrder(t *testing.T) {
	old := &property{Key: "label", ValueType: "text", ValuePolicy: "strict", Options: "A\n06,LTS\n001"}
	for _, tc := range []struct {
		options string
		tighten bool
	}{
		{"001\n06,LTS\nA", false}, {"A\n001\n06,LTS\na", false}, {"A\n06,LTS\n1", true},
		{"a\n06,LTS\n001", true}, {"A\n06\nLTS\n001", true},
	} {
		next := *old
		next.Options = tc.options
		if tighter(old, &next) != tc.tighten {
			t.Fatalf("unexpected tightening for %q", tc.options)
		}
	}
	if identityChanges("甲|A\n乙|B", "乙|B\n甲|A") || !identityChanges("甲|A\n乙|B", "甲|B\n乙|A") {
		t.Fatal("candidate presentation order confused with remapping")
	}
	old.ValuePolicy = "free"
	if validateProperty(old) == nil {
		t.Fatal("a free field silently ignored its enum")
	}
}

func TestPropertyTypeMustBeExplicit(t *testing.T) {
	for _, typ := range []string{"version", "string", ""} {
		field := &property{Key: "series", ValueType: typ}
		canonicalizeProperty(field)
		if field.ValueType != typ || validateProperty(field) == nil {
			t.Fatalf("unsupported type %q was accepted or rewritten", typ)
		}
	}
	field := &property{Key: "version", ValueType: "text"}
	canonicalizeProperty(field)
	if err := validateProperty(field); err != nil {
		t.Fatal("a user-defined field name must remain independent of the type", err)
	}
}

func TestDynamicEnumAlwaysChecksItsActualSource(t *testing.T) {
	for _, policy := range []string{"", "free", "strict", "suggested", "unsupported"} {
		f := &property{Key: "area", ValueType: "text", ValuePolicy: policy, RefRelationProp: "item.choices"}
		canonicalizeProperty(f)
		reject := policy == "suggested" || policy == "unsupported"
		if (validateProperty(f) != nil) != reject || !reject && f.ValuePolicy != "strict" {
			t.Fatalf("unexpected policy %q becomes %q", policy, f.ValuePolicy)
		}
	}
	e := orderPlan(1)
	e.queued["product"].Properties = nil
	if len(e.preview(e.queued["product"], retirement{}).BlockedBy) == 0 {
		t.Fatal("deleted dynamic source accepted")
	}
	e = orderPlan(1)
	e.queued["guide"].Properties = e.queued["guide"].Properties[:1]
	if len(e.preview(e.queued["guide"], retirement{}).BlockedBy) == 0 {
		t.Fatal("deleted question input accepted")
	}
}

func TestInstanceNamesKeepPunctuation(t *testing.T) {
	tpe := &blueprint{InstancePolicy: "strict", InstanceList: "设备,海外 | 别名，乙\n设备、国内"}
	canonicalize(tpe)
	names, err := dictionary(tpe.InstanceList)
	if err != nil || len(names) != 3 || names["别名，乙"] != "设备,海外" || names["设备、国内"] != "设备、国内" {
		t.Fatalf("candidate boundaries changed %v %v", names, err)
	}
	if _, found := names["设备"]; found {
		t.Fatal("invented an undeclared alias")
	}
}

func TestLiteralInputAndStrictAttributes(t *testing.T) {
	raw := `{"plain":"[123]","one":"06,LTS","many":["06","LTS"],"paired":[{"owner":"A","value":"X"},{"owner":"B","value":"Y"}]}`
	fields, err := parseAttributes(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(choices(fields["plain"]), []string{"[123]"}) || !slices.Equal(choices(fields["one"]), []string{"06,LTS"}) ||
		!slices.Equal(choices(fields["many"]), []string{"06", "LTS"}) {
		t.Fatal(fields)
	}
	encoded, err := classifiedValues(fields)
	if err != nil {
		t.Fatal(err)
	}
	round, err := parseAttributes(encoded)
	if err != nil || !maps.Equal(round, fields) {
		t.Fatalf("round trip: %v %v", round, err)
	}
	for _, bad := range []string{`{"x":"a","x":"b"}`, `{"x":[{"owner":"a","value":"z","value":"w"}]}`, `{"x":1}`, `{"x":"  "}`, `{"x":["a",null]}`, `{"x":[{"value":"A"}]}`} {
		if _, err = parseAttributes(bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	values := mergeChoices(fields["paired"], fields["paired"])
	if len(valueRows(values)) != 2 || !attributeMatches(fields["one"], "06,LTS") || attributeMatches(fields["one"], "LTS") {
		t.Fatal(values)
	}
	for _, raw := range []string{`[{"key":"x","key":"y","value_type":"text"}]`, `[{"key":"x","value_type":"range","ranges":[{"unlimited":true}]}]`} {
		if _, err = definition(&domain.MetaSchema{Properties: json.RawMessage(raw)}); err == nil {
			t.Fatal("ambiguous schema JSON accepted")
		}
	}
}
