package biz

import (
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func mergedOrderPlan() *evolution {
	e := orderPlan(1)
	delete(e.published, "guide")
	delete(e.queued, "guide")
	delete(e.queued, "product")
	e.retired["product"] = retirement{"merge", "other"}
	return e
}

func TestBlueprintOriginalOrderMovesTheReviewToTheDestination(t *testing.T) {
	e := mergedOrderPlan()
	check := func() {
		t.Helper()
		if e.verifyCoverage() == nil {
			t.Fatal("merged order silently accepted")
		}
		checks := e.plan()
		if !slices.ContainsFunc(checks, func(c *meta.SchemaChange) bool {
			return c.SchemaId == "other" && c.ReviewRequired && c.CoverageToken != ""
		}) {
			t.Fatalf("destination did not request a review %+v", checks)
		}
	}
	check() // The destination still has no local changes. The original list would disappear.
	to := e.queued["other"]
	to.OrderedSets = orderFixture(2)["product"].OrderedSets
	check() // A new member in a moved branch is still a change to an existing order.
	approveDraft(e)
	if err := e.verifyCoverage(); err != nil {
		t.Fatal(err)
	}
	e.inputs++
	if e.verifyCoverage() == nil {
		t.Fatal("new observation accepted a stale review")
	}
	e.inputs--
	e.retired["product"] = retirement{"archive", ""}
	if to.CoverageReview == e.reviewToken("other", e.queued) {
		t.Fatal("a changed disposition retained approval")
	}
}

func TestBlueprintMergeOfAnUnboundListPreservesItsScope(t *testing.T) {
	e := mergedOrderPlan()
	to := e.queued["other"]
	to.OrderedSets = orderFixture(1)["product"].OrderedSets
	// A label and storage type are not the identity of an owner-scoped list.
	to.OrderedSets[0].Label = "新显示名"
	if err := e.verifyCoverage(); err != nil {
		t.Fatalf("a storage-only move required a receipt: %v", err)
	}
	for _, c := range e.plan() {
		if c.ReviewRequired || c.CoverageToken != "" {
			t.Fatalf("unchanged scope offered a misleading review: %+v", c)
		}
	}
	to.OrderedSets[0].OwnerId = "product-b"
	if e.verifyCoverage() == nil {
		t.Fatal("moving to another owner was treated as a storage-only move")
	}
}

func TestBlueprintMergePreviewsOwnersStoredInAnotherType(t *testing.T) {
	e := orderPlan(1)
	for _, graph := range []definitions{e.published, e.queued} {
		delete(graph, "guide")
		graph["other"].OrderedSets = graph["product"].OrderedSets
		graph["product"].OrderedSets = nil
	}
	from := e.queued["product"]
	if r := e.preview(from, retirement{"merge", "other"}); len(r.BlockedBy) != 0 {
		t.Fatalf("explicitly retained owner was considered missing: %+v", r)
	}
	if len(e.retired) != 0 || e.topicTypes["product-a"] != "product" {
		t.Fatal("a preview changed the saved destination")
	}
	if r := e.preview(from, retirement{"archive", ""}); len(r.BlockedBy) == 0 {
		t.Fatal("archive borrowed a previous preview's destination")
	}
}

func TestBlueprintMergedObservationUsesStableTopic(t *testing.T) {
	e := mergedOrderPlan()
	old := &domain.WikiPage{TopicId: "t", SchemaId: "product"}
	plan := &publicationPlan{schema: e, byID: map[string]*domain.WikiPage{"old": old}}
	moved := &candidate{page: &domain.WikiPage{TopicId: "t", SchemaId: "other"}, documents: []inputDocument{{previous: Publication{ID: "old"}}}}
	if plan.observationSource(moved).previous != old || moved.previous != nil {
		t.Fatal("the prior observation must be available without reusing the old address")
	}
	moved.page.TopicId = "another"
	if plan.observationSource(moved).previous != nil {
		t.Fatal("borrowed another subject's evidence")
	}
	moved.page.TopicId = "t"
	moved.page.SchemaId = "unrelated"
	if plan.observationSource(moved).previous != nil {
		t.Fatal("borrowed an unrelated route")
	}
}
