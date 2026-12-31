package biz

import (
	"testing"

	source "example.com/wiki/internal/domain/contracts/source"
)

func TestSourceContinuityRequiresSameSlotAndCommittedDestination(t *testing.T) {
	types := orderFixture(1)
	r := releasedRoutes{
		now:      definitions{"other": types["other"]},
		archived: definitions{"product": types["product"], "guide": types["guide"]},
		moves:    map[string]retirement{"product": {"merge", "guide"}, "guide": {"merge", "other"}},
	}
	edge := sourceBinding{"s", "original", "line", "product"}
	if got := r.follow(edge, edge); got != types["other"] {
		t.Fatal(got)
	}
	for _, prior := range []sourceBinding{
		{}, {"elsewhere", "original", "line", "product"}, {"s", "another", "line", "product"},
		{"s", "original", "new", "product"}, {"s", "original", "line", "guide"},
	} {
		if r.follow(prior, edge) != nil {
			t.Errorf("borrowed history from %+v", prior)
		}
	}
	for _, stop := range []retirement{{"merge", "product"}, {"merge", "missing"}, {"archive", ""}, {"delete", ""}, {}} {
		r.moves["guide"] = stop
		if r.follow(edge, edge) != nil {
			t.Errorf("continued after %+v", stop)
		}
	}
}

func TestSourceContinuityUsesPublishedTargetEvenIfNextDraftDiffers(t *testing.T) {
	e := orderPlan(1)
	e.ledger.archived = definitions{"product": e.published["product"]}
	delete(e.published, "product")
	e.retired["product"] = retirement{strategy: "archive"}
	e.ledger.exits = map[string]retirement{"product": {"merge", "other"}}
	// A stale draft can restore product or retitle other without changing
	// the authoritative receiving type of this original observation.
	e.queued["other"].Title = "草稿"
	s := Snapshot{Space: "s", ID: "doc", Attributes: map[string]string{"@targets": `[{"key":"first","schema_id":"product"}]`}}
	row := &source.Classification{Key: "first", SchemaId: "product"}
	if got := e.classificationType(s, row); got != e.published["other"] {
		t.Fatal(got)
	}
	row.Key = "second"
	if e.classificationType(s, row) != nil {
		t.Fatal("new slot reused retired ID")
	}
	row.SchemaId = "guide"
	if e.classificationType(s, row) != e.queued["guide"] {
		t.Fatal("normal draft classification lost")
	}
	if _, err := configBindings("s", "doc", map[string]string{"@targets": `[{"key":"first","schema_id":"product","anchors":["p1"]},{"key":"first","schema_id":"guide","anchors":["p2"]}]`}); err == nil {
		t.Fatal("overwrote a duplicate slot")
	}
}
