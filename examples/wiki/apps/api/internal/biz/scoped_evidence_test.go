package biz

import (
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/vocabulary"
)

func scopeFixture() (*searchSet, scopeResolver) {
	types := orderFixture(1)
	model := types["guide"]
	for _, key := range []string{"item", "region"} {
		propertyByKey(model, key).Applicability = true
	}
	model.Properties = append(model.Properties,
		&property{Key: "day", ValueType: "date", Applicability: true},
		&property{Key: "tier", ValueType: "text", ValuePolicy: "strict", Options: "金卡\n银卡", Applicability: true})
	q := &searchSet{
		topicKeys: map[string]string{"owner-a": "A", "owner-b": "B"},
		req:       &retrieve.SearchKnowledgeRequest{Subject: "owner-a"},
		entities:  map[string]*subjectValues{},
	}
	for key, value := range map[string]string{"A": "华东", "B": "华西"} {
		q.entities[key] = &subjectValues{schema: types["product"], attributes: map[string]string{"choices": value},
			facts: []*wiki.AttributeFact{{Key: "choices", Value: value, Evidence: []string{key + "@1#field/choices"}}}}
	}
	return q, scopeResolver{model, q.entity, func(key string) *subjectValues { return q.entities[key] }}
}

func TestScopedEvidenceUnrestrictedIsTyped(t *testing.T) {
	q, r := scopeFixture()
	row := &scope{Subject: "A", Unrestricted: []string{"region", "tier", "day"}}
	if err := r.bind(row); err != nil || !slices.Equal(row.ContextEvidence, []string{"A@1#field/choices"}) {
		t.Fatal("unrestricted row missing its own catalog evidence", row, err)
	}
	for _, example := range []struct {
		key, value string
		covered    bool
	}{
		{"region", "华东", true}, {"region", "华西", false}, {"region", " 华东", false},
		{"tier", "金卡", true}, {"tier", "特别卡", false}, {"day", "2024-02-29", true},
		{"day", "2026-02-29", false}, {"day", "0000-03-01", false}, {"day", "2024-2-1", false},
		{"undeclared", "任意", false}, {"edition", "R10", false},
	} {
		q.req.Conditions = map[string]string{example.key: example.value}
		if got := q.matchRow(r.schema, row); (got == vocabulary.Covered) != example.covered {
			t.Errorf("%s=%q: got %s", example.key, example.value, got.String())
		}
	}
	q.req.Conditions = map[string]string{"region": "华东"}
	if q.matchRow(nil, row) == vocabulary.Covered {
		t.Fatal("untyped evidence treated as covered")
	}
	row.Catalogs = nil
	if q.matchRow(r.schema, row) == vocabulary.Covered {
		t.Fatal("old unbound wildcard covered current request")
	}
	q.entities["A"].facts[0].Evidence = []string{"A@1#p1"}
	if err := r.bind(row); err == nil {
		t.Fatal("descriptive header supplied an unregistered vocabulary")
	}
	q.entities["A"].facts[0].Evidence = []string{"A@1#field/choices"}
	q.entities["A"].facts[0].Key = "different"
	if err := r.bind(row); err == nil {
		t.Fatal("accepted a catalog without field-specific evidence")
	}
}

func TestScopedEvidenceRejectsInvalidInputs(t *testing.T) {
	q, r := scopeFixture()
	for _, row := range []*scope{
		{Subject: "A", Values: map[string]string{"region": "华西"}},
		{Subject: "A", Values: map[string]string{"tier": "钻石"}},
		{Subject: "A", Values: map[string]string{"day": "1900-02-29"}},
		{Subject: "A", Values: map[string]string{"edition": "R10"}},
		{Subject: "A", Unknown: []string{"missing"}},
		{Subject: "A", Unrestricted: []string{"tier", "tier"}},
		{Subject: "A", Unknown: []string{"tier"}, Unrestricted: []string{"tier"}},
		{Subject: "A", Values: map[string]string{"tier": "金卡"}, Unrestricted: []string{"tier"}},
		{Subject: "absent", Unrestricted: []string{"tier"}},
		{Unrestricted: []string{"region"}},
	} {
		if err := r.bind(row); err == nil {
			t.Errorf("invalid evidence was accepted: %#v", row)
		}
	}
	for _, raw := range []string{
		`{"p1":[{"subject":"absent","unrestricted":["region"]}]}`,
		`{"p1":[{"subject":"owner-b","unrestricted":["region"]}]}`,
		`{"p1":[{"subject":"owner-a","product":"owner-b"}]}`,
		`{"p1":[{"subject":"owner-a","values":{"tier":"钻石"}}]}`,
		`{"p1":[{"subject":"owner-a","values":{"day":"2026-02-29"}}]}`,
		`{"p1":[{"subject":"owner-a","values":{"tier":"银卡","tier":"金卡"}}]}`,
		`{"*":[{"subject":"owner-a","values":{"tier":"金卡"}}],"p1":[{"unrestricted":["tier"]}]}`,
	} {
		attrs := map[string]string{"item": "owner-a", "@scopes": raw}
		if _, err := q.rawConditions(r.schema, attrs, indexRow{Item: "p1"}, &entry{}); err == nil {
			t.Errorf("invalid original accepted: %s", raw)
		}
	}
}

func TestScopedEvidenceInheritsExactlyEveryTuple(t *testing.T) {
	q, r := scopeFixture()
	const rows = `{"*":[{"subject":"owner-a","values":{"day":"2024-01-01","tier":"金卡"}},{"subject":"owner-a","values":{"day":"2024-01-02","tier":"银卡"}}],"p1":[{"values":{"region":"华东"}}],"p2":[{"unknown":["tier"]}]}`
	attrs := map[string]string{"item": "owner-a", "@scopes": rows}
	item := &entry{}
	if _, err := q.rawConditions(r.schema, attrs, indexRow{Item: "p1"}, item); err != nil || len(item.Scopes) != 2 {
		t.Fatal("lost a matching parent", err, item.Scopes)
	}
	for _, test := range []struct {
		day, tier string
		want      bool
	}{
		{"2024-01-01", "金卡", true}, {"2024-01-02", "银卡", true},
		{"2024-01-02", "金卡", false}, {"2024-01-01", "银卡", false},
	} {
		q.req.Conditions = map[string]string{"day": test.day, "tier": test.tier, "region": "华东"}
		if _, got := q.applicable(r.schema, item.Scopes); (got == vocabulary.Covered) != test.want {
			t.Errorf("inherited %+v: %s", test, got.String())
		}
	}
	if _, err := q.rawConditions(r.schema, attrs, indexRow{Item: "p2"}, item); err != nil || len(item.Scopes) != 2 {
		t.Fatal(err, item.Scopes)
	}
	if _, set := item.Scopes[0].Values["tier"]; set || !slices.Contains(item.Scopes[0].Unknown, "tier") {
		t.Fatal("explicit unknown inherited an equality", item.Scopes)
	}
}

func TestScopedEvidenceDoesNotNormalizeAnAddress(t *testing.T) {
	q, r := scopeFixture()
	q.topicKeys = map[string]string{"first": "service/A.md", "second": "service/a.md"}
	q.entities = map[string]*subjectValues{"service/A.md": q.entities["A"], "service/a.md": q.entities["B"]}
	q.aliases = map[string][]string{"east": {"service/A.md"}}
	owner := dimensions(r.schema).owner
	for _, selector := range []string{"first", "service/A.md", "EaSt"} {
		q.req.Subject = selector
		if !q.subjectMatches(owner, "service/A.md") || q.subjectMatches(owner, "service/a.md") {
			t.Fatal("case folding changed the resolved object's identity", selector)
		}
	}
}

func TestScopedEvidenceSubjectAndFilterStayPaired(t *testing.T) {
	q, r := scopeFixture()
	propertyByKey(r.schema, "region").Applicability = false
	fields := map[string]string{
		"item":   packChoices([]string{"A", "B"}),
		"region": packRows([]attributeChoice{{Owner: "owner-a", Value: "华东"}, {Owner: "owner-b", Value: "华西"}}),
	}
	for _, subject := range []string{"owner-a", "A"} {
		q.req.Subject = subject
		q.req.Filters = map[string]string{"region": "华东"}
		if !q.accepts(r.schema, r.schema.Id, fields) {
			t.Fatal("lost an exact owner pair", subject)
		}
		q.req.Filters["region"] = "华西"
		if q.accepts(r.schema, r.schema.Id, fields) {
			t.Fatal("borrowed a different owner's value", subject)
		}
	}
}

func TestScopedEvidenceRelationPrefersStableTopic(t *testing.T) {
	p := planFor("s", orderPlan(1))
	p.nextRegistry = topicRegistry{"owner-a": {ID: "owner-a", Key: "renamed", Schema: "product"}}
	p.current["renamed"] = &candidate{page: &domain.WikiPage{TopicId: "owner-a", PageKey: "renamed", SchemaId: "product"}}
	p.current["owner-a"] = &candidate{page: &domain.WikiPage{TopicId: "other", PageKey: "owner-a", SchemaId: "product"}}
	owner := propertyByKey(p.schema.queued["guide"], "item")
	if got, err := p.relations(owner, "owner-a"); err != nil || got != "renamed" {
		t.Fatal(got, err)
	}
	p.nextRegistry["owner-a"] = topicRow{ID: "owner-a", Key: "renamed", Schema: "product", Retired: true}
	if _, err := p.relations(owner, "owner-a"); err == nil {
		t.Fatal("retired owner shadowed by an address")
	}
}
