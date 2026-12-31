package biz

import (
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestScopedEvidenceFactFiltersRequireLiveMatchingPairs(t *testing.T) {
	defs := orderFixture(1)
	defs["guide"].Properties = append(defs["guide"].Properties,
		&property{Key: "place", ValueType: "text", RefRelationProp: "item.choices", ValuePolicy: "strict"},
		&property{Key: "day", ValueType: "date"})
	c, err := newFactCatalog(defs, nil)
	if err != nil {
		t.Fatal(err)
	}
	item := &wiki.AttributeFact{Key: "item", Value: "A", Evidence: []string{"source@1#field/item"}}
	place := &wiki.AttributeFact{Key: "place", Value: "华东", Evidence: []string{"source@1#field/place"}}
	day := &wiki.AttributeFact{Key: "day", Value: "2026-02-29", Evidence: []string{"source@1#field/day"}}
	source := servingTopic{schema: "guide", key: "G", attrs: map[string]string{"item": "A", "place": "华东", "day": "2026-02-29"}, facts: []*wiki.AttributeFact{item, place, day}}
	product := servingTopic{schema: "product", key: "A", attrs: map[string]string{"choices": "华东"}, facts: []*wiki.AttributeFact{{Key: "choices", Value: "华东", Evidence: []string{"owner@1#field/choices"}}}}
	k := factKey{Topic: "guide-a", Owner: "product-a", Question: "q"}
	c.topics[k.Topic], c.topics[k.Owner] = source, product
	q := &searchSet{req: &retrieve.SearchKnowledgeRequest{Filters: map[string]string{"place": "华东"}}, topicKeys: map[string]string{"product-a": "A"}}
	if !q.factFilters(c, k, nil) {
		t.Fatal("valid dependent filter lost")
	}
	for _, remaining := range [][]*wiki.AttributeFact{{item, day}, {place, day}, {item, {Key: "place", Value: "华西", Evidence: []string{"other@2#field/place"}}}} {
		test := source
		test.facts = remaining
		c.topics[k.Topic] = test
		if q.factFilters(c, k, nil) {
			t.Fatal("old summary authorized a filter without its original", remaining)
		}
	}
	c.topics[k.Topic] = source
	product.facts = nil
	c.topics[k.Owner] = product
	if q.factFilters(c, k, nil) {
		t.Fatal("withdrawn catalog allowed a dependent property")
	}
	q.req.Filters = map[string]string{"day": "2026-02-29"}
	if q.factFilters(c, k, nil) {
		t.Fatal("matching malformed date passed a structured query")
	}
}
