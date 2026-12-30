package biz

import (
	"slices"
	"testing"

	"example.com/wiki/app/internal/criteria"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

func TestScopedEvidenceRawFiltersCheckOriginalAttributes(t *testing.T) {
	q, r := scopeFixture()
	model := r.schema
	for _, key := range []string{"region", "tier", "day"} {
		propertyByKey(model, key).Applicability = false
	}
	for _, test := range []struct {
		key, value string
		ok         bool
	}{
		{"tier", "钻石", false}, {"tier", "金卡", true}, {"day", "2026-02-29", false}, {"day", "2024-02-29", true},
		{"region", "华东", true}, {"region", "华西", false},
	} {
		q.req.Filters = map[string]string{test.key: test.value}
		attrs := map[string]string{"item": "owner-a", test.key: test.value, "@scopes": `{"p1":[{"subject":"owner-a"}]}`}
		item := &entry{}
		fields, err := q.rawConditions(model, attrs, indexRow{item: "p1"}, item)
		if (err == nil && q.accepts(model, model.Id, fields)) != test.ok {
			t.Errorf("unexpected property check %+v: %v", test, err)
		}
		if test.key == "region" && test.ok && (len(item.Scopes) != 1 || !slices.Contains(item.Scopes[0].ContextEvidence, "A@1#field/choices")) {
			t.Fatal("missing the active owner's evidence", item.Scopes)
		}
	}
}

func TestScopedEvidenceRawPointUsesExactOwnerAndRevision(t *testing.T) {
	q, _ := scopeFixture()
	q.typed = orderFixture(1)
	q.topicKeys["product-a"] = "A"
	model := q.typed["guide"]
	cat, err := criteria.New(q.typed)
	if err != nil {
		t.Fatal(err)
	}
	q.filterCatalog = cat
	f := propertyByKey(model, "edition")
	fields := map[string]string{"item": "A"}
	row := attributeChoice{Owner: "product-a", Value: "R10", Point: &meta.Point{Kind: "member", SetId: "collection", BranchId: "main", MemberId: "early", Revision: 1}}
	if !q.rawChoice(f, row, fields, nil) {
		t.Fatal("lost current point")
	}
	for _, modify := range []func(*attributeChoice){
		func(x *attributeChoice) { x.Owner = "owner-b" }, func(x *attributeChoice) { x.Point.BranchId = "side" },
		func(x *attributeChoice) { x.Point.Revision = 2 }, func(x *attributeChoice) { x.Point.MemberId = "late" },
		func(x *attributeChoice) { x.Point.Kind = "text" }, func(x *attributeChoice) { x.Point = nil },
	} {
		v := row
		point := *row.Point
		v.Point = &point
		modify(&v)
		if q.rawChoice(f, v, fields, nil) {
			t.Errorf("malformed point accepted %+v", v)
		}
	}
	f.OwnerRelation = ""
	if q.rawChoice(f, row, fields, nil) {
		t.Fatal("guessed the raw carrier's self identity")
	}
}

func TestScopedEvidenceMalformedOriginalRetainedOnlyAsUnknown(t *testing.T) {
	q, r := scopeFixture()
	q.req.Subject = ""
	q.typed = definitions{"guide": r.schema}
	q.results = map[int64]*scored{}
	q.signals = map[int64]*signals{}
	index := indexRow{id: 1, channel: "raw", item: "p1"}
	unit := fragment{Entry: &entry{Text: "原文", Evidence: []string{"source@1#p1"}}}
	route := Snapshot{Attributes: map[string]string{"schema_id": "guide", "item": "owner-a", "@scopes": `{"p1":[{"subject":"unknown","unrestricted":["tier"]}]}`}}
	if err := q.routeOriginal(index, unit, []Snapshot{route}); err != nil || q.results[1] == nil || q.results[1].hit.Coverage != "unknown" {
		t.Fatal("malformed annotation erased the reference or authorized a hit", err, q.results)
	}
	delete(q.results, 1)
	q.req.Subject = "owner-a"
	if err := q.routeOriginal(index, unit, []Snapshot{route}); err != nil || q.results[1] != nil {
		t.Fatal("unknown material entered a constrained answer", err, q.results)
	}
}
