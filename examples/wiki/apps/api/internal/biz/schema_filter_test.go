package biz

import (
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestConditionFacetRequiresSameExplicitObject(t *testing.T) {
	model := orderFixture(1)["guide"]
	model.Properties = append(model.Properties, &property{Key: "offer", ValueType: "text", RefRelationProp: "item.choices"})
	attrs := map[string]string{
		"item":   packChoices([]string{"A", "B"}),
		"region": packRows([]attributeChoice{{Owner: "a", Value: "东"}, {Owner: "b", Value: "西"}}),
		"offer":  packRows([]attributeChoice{{Owner: "a", Value: "银卡"}, {Owner: "b", Value: "金卡"}}),
	}
	q := &searchSet{topicKeys: map[string]string{"a": "A", "b": "B"}, req: &retrieve.SearchKnowledgeRequest{}}
	tests := []struct {
		filters map[string]string
		want    bool
	}{
		{map[string]string{"region": "东", "item": "A"}, true},
		{map[string]string{"region": "西", "item": "A"}, false},
		{map[string]string{"region": "东", "offer": "金卡"}, false},
		{map[string]string{"region": "东", "offer": "银卡"}, true},
		{map[string]string{"region": "东", "offer": "银卡", "item": "B"}, false},
	}
	for _, test := range tests {
		q.req.Filters = test.filters
		if got := q.accepts(model, model.Id, attrs); got != test.want {
			t.Errorf("filters=%v got %v", test.filters, got)
		}
	}
}

func TestPairedFilterRejectsAddressesAndWithdrawnOwners(t *testing.T) {
	q := &searchSet{topicKeys: map[string]string{"a": "A"}}
	for _, unknown := range []string{"A", "retired"} {
		raw := packRows([]attributeChoice{{Owner: unknown, Value: "东"}})
		if len(q.matchingOwners(raw, "东", "A", "")) > 0 {
			t.Fatal("missing topic resolved as a page")
		}
	}
	if !q.matchingOwners("东", "东", "A", "")["A"] {
		t.Fatal("single implicit owner lost")
	}
}

func TestOrderedRowMustBelongToActualTopicAndBranch(t *testing.T) {
	e := orderPlan(1)
	p := planFor("s", e)
	p.current["A"] = &candidate{page: &domain.WikiPage{TopicId: "product-a", PageKey: "A", SchemaId: "product"}}
	c := &candidate{page: &domain.WikiPage{TopicId: "guide-a", PageKey: "G", SchemaId: "guide", Attributes: map[string]string{"item": "A"}}, schema: e.queued["guide"]}
	f := propertyByKey(c.schema, "edition")
	raw := func(owner, value string, revision int32) string {
		return packRows([]attributeChoice{{Owner: owner, Value: value, Point: &meta.Point{Kind: "member", SetId: "collection", BranchId: "main", Revision: revision, MemberId: "early"}}})
	}
	for _, v := range []string{raw("product-b", "R10", 1), raw("product-a", "R2", 1), raw("product-a", "R10", 2), "R10"} {
		if err := p.validateValues(c, f, v); err == nil {
			t.Errorf("untrusted value accepted: %s", v)
		}
	}
	v := raw("product-a", "R10", 1)
	if err := p.validateValues(c, f, v); err != nil {
		t.Fatal(err)
	}
	facts := []*wiki.AttributeFact{{Key: "edition", Value: v, Evidence: []string{"s@1#x"}}}
	c.previous = &domain.WikiPage{Attributes: map[string]string{"edition": v}, AttributeFacts: definitionJSON(facts)}
	c.facts = facts
	next := orderPlan(2)
	next.queued["product"].OrderedSets[0].Branches[0].Members[0].Label = "改名"
	approveDraft(next)
	p.schema = next
	c.schema = next.queued["guide"]
	f = propertyByKey(c.schema, "edition")
	if err := p.validateValues(c, f, v); err != nil {
		t.Fatal(err)
	}
	projection := c.page.Attributes[f.Key]
	rows := valueRows(projection)
	if len(rows) != 1 || rows[0].Value != "改名" || rows[0].Point.Revision != 2 || c.facts[0].Value != v {
		t.Fatal("did not preserve the original identity and evidence", projection)
	}
	c.facts[0].Evidence = []string{"s@2#x"}
	if err := p.validateValues(c, f, v); err == nil {
		t.Fatal("accepted a new observation bound to an expired revision")
	}
}

func TestSingleValueAndUniqueCollections(t *testing.T) {
	fields, err := inputFields(Snapshot{Attributes: map[string]string{"literal": `["A","B"]`}})
	if err != nil || !slices.Equal(choices(fields["literal"]), []string{`["A","B"]`}) {
		t.Fatal(fields, err)
	}
	p := planFor("s", orderPlan(1))
	f := &property{Key: "tags", ValueType: "text", Multiple: true}
	value := packChoices([]string{"Alpha", "alpha", "Alpha"})
	got, err := p.fieldValue(&candidate{}, Snapshot{}, f, value)
	if err != nil || !slices.Equal(choices(got), []string{"Alpha", "alpha"}) {
		t.Fatal(got, err)
	}
	f.Multiple = false
	if _, err := p.fieldValue(&candidate{}, Snapshot{}, f, packChoices([]string{"Alpha", "Alpha"})); err == nil {
		t.Fatal("duplicate scalar field accepted")
	}
}

func TestSingleValueDoesNotHideInvalidCounterEvidence(t *testing.T) {
	m := orderFixture(1)["product"]
	f := &property{Key: "status", ValueType: "text", Label: "状态", ValuePolicy: "strict", Options: "a\nb"}
	m.Properties = append(m.Properties, f)
	p := planFor("s", orderPlan(1))
	c := &candidate{schema: m, page: &domain.WikiPage{Attributes: map[string]string{"status": "a"}}}
	if _, err := p.fieldValue(c, Snapshot{}, f, packChoices([]string{"a", "b"})); err == nil {
		t.Fatal("multiple choices for one scalar")
	}
	c.facts = []*wiki.AttributeFact{{Key: "status", Value: "a"}, {Key: "status", Value: "c"}}
	if p.checkAttributes(c) == nil {
		t.Fatal("invalid conflicting source not checked")
	}
}

func TestStableQuestionAllowsOwnerScopedCollectionNames(t *testing.T) {
	e := orderPlan(1)
	private := orderFixture(1)["product"].OrderedSets[0]
	private.OwnerId = "other-owner"
	e.topicTypes["other-owner"] = "other"
	other := e.queued["other"]
	other.OrderedSets = []*meta.OrderedSet{private}
	other.Properties = []*property{{Key: "local", ValueType: "ordered_set", OrderedSetId: "collection"}}
	if err := e.verifyOwners(e.topicTypes); err != nil {
		t.Fatal(err)
	}
	e.queued["guide"].Properties[1].Ranges[0].OwnerId = "other-owner"
	if err := e.verifyOwners(e.topicTypes); err == nil {
		t.Fatal("another owner's range accepted")
	}
}
