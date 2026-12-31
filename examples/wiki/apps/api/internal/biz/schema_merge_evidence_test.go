package biz

import (
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestInboundActualSelectionsFollowStableOwners(t *testing.T) {
	e := orderPlan(1)
	plan, _ := inboundPreview(t, e)
	e.queued = plan.types
	delete(e.queued, "product")
	e.retired["product"] = retirement{"merge", "other"}
	p := planFor("s", e)
	target := propertyByKey(e.queued["guide"], "item")
	source := Snapshot{ID: "g", Route: "route", Cursor: "v"}
	linked := &domain.WikiPage{TopicId: "guide-a", SchemaId: "guide", PageKey: "G",
		AttributeFacts: definitionJSON([]*wiki.AttributeFact{
			{Key: "item", Value: packChoices([]string{"B", "A"}), Evidence: []string{"g@v#field/route/item"}},
			{Key: "item", Value: "C", Evidence: []string{"g@v#field/other/item"}},
		})}
	p.pointers[source.pointer()] = Publication{ID: "guide", Cursor: "v"}
	p.byID["guide"] = linked
	for _, key := range []string{"A", "B", "C"} {
		p.old[key] = &domain.WikiPage{PageKey: key, TopicId: "topic-" + key, SchemaId: "product"}
		p.current["new"+key] = &candidate{page: &domain.WikiPage{PageKey: "new" + key, TopicId: "topic-" + key, SchemaId: "other"}}
		p.redirects[key] = "new" + key
	}
	got, err := p.resolveRelation(source, target, packChoices([]string{"A", "B"}))
	if err != nil || !slices.Equal(choices(got), []string{"newA", "newB"}) {
		t.Fatal("stable owner set rejected", got, err)
	}
	if _, err = p.resolveRelation(source, target, packChoices([]string{"A", "C"})); err == nil {
		t.Fatal("silently switched to another owner")
	}
	p.current["newA"].page.TopicId = "unrelated"
	if _, err = p.resolveRelation(source, target, packChoices([]string{"A", "B"})); err == nil {
		t.Fatal("old address now identifies a different owner")
	}
	source.Cursor = "new-revision"
	if _, err = p.resolveRelation(source, target, packChoices([]string{"A", "C"})); err != nil {
		t.Fatal("explicit later source should be interpreted separately", err)
	}
	e.pages["guide"] = []string{"", "G"}
	if !p.awaitingMergeSources("other") {
		t.Fatal("preview read a suspended incoming relation")
	}
}

func TestInboundSelectionRequiresFieldEvidenceEvenForOneSource(t *testing.T) {
	snap := Snapshot{ID: "guide", Cursor: "v", Route: "left"}
	page := &domain.WikiPage{
		SourceRefs: []string{"guide@v#p1"},
		Attributes: map[string]string{"owner": "A"},
	}
	for _, raw := range []string{"", "[]", "null", "[", `[{"key":"owner","value":"A","evidence":["guide@v#field/right/owner"]}]`} {
		page.AttributeFacts = []byte(raw)
		if previousSelection(page, snap, "owner") != "" {
			t.Fatalf("inferred a link without its field evidence: %s", raw)
		}
	}
}

func TestInboundDynamicProofUsesWholeOriginalValueSet(t *testing.T) {
	fields := map[string]*property{"labels": {Key: "labels", Multiple: true, ValueType: "text"}}
	page := &domain.WikiPage{Title: "平台", Attributes: map[string]string{"labels": packChoices([]string{"06,LTS", "春季", "R2"})}}
	values := map[string]string{}
	includeMergeFields(values, map[string]string{"labels": packChoices([]string{"R2", "06,LTS"})})
	if verifyMergeChoices(page, values, fields) == nil {
		t.Fatal("lost a source value")
	}
	includeMergeFields(values, map[string]string{"labels": "春季"})
	if err := verifyMergeChoices(page, values, fields); err != nil {
		t.Fatal(err)
	}
	includeMergeFields(values, map[string]string{"labels": "06"})
	if verifyMergeChoices(page, values, fields) == nil {
		t.Fatal("invented a new value")
	}
}
