package biz

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

func TestBlueprintImpactReviewsEveryCandidateForQuestionChanges(t *testing.T) {
	e := orderPlan(1)
	e.pages[""] = []string{"原稿"}
	e.queued["guide"].Questions[0].Label = "问题简称"
	c := e.preview(e.queued["guide"], retirement{})
	if c.PageCount != 1 || c.IndirectPageCount != 4 || !slices.Equal(c.ReviewPageKeys, []string{"A", "B", "C", "D", "原稿"}) || len(c.ExitingPageKeys) != 0 {
		t.Fatalf("not all candidates visible %+v", c)
	}
}

func TestBlueprintImpactSeparatesRetiredAndRetainedPages(t *testing.T) {
	e := orderPlan(1)
	source := e.queued["other"]
	archive := e.preview(source, retirement{"archive", ""})
	if len(archive.ReviewPageKeys) != 0 || !slices.Equal(archive.ExitingPageKeys, []string{"D"}) {
		t.Fatalf("archive %+v", archive)
	}
	merge := e.preview(source, retirement{"merge", "product"})
	if !slices.Equal(merge.ReviewPageKeys, []string{"A", "B", "C", "D"}) || !slices.Equal(merge.ExitingPageKeys, []string{"D"}) {
		t.Fatalf("a merge must also review dependents %+v", merge)
	}
	delete(e.queued, "other")
	e.retired["other"] = retirement{"delete", ""}
	e.queued["product"].Title = "产品清单"
	batch := e.preview(e.queued["product"], retirement{})
	if !slices.Equal(batch.ReviewPageKeys, []string{"A", "B", "C"}) || !slices.Equal(batch.ExitingPageKeys, []string{"D"}) {
		t.Fatalf("multiple edits %+v", batch)
	}
}

func TestBlueprintImpactIncludesForeignListOwners(t *testing.T) {
	e := orderPlan(1)
	for _, graph := range []definitions{e.published, e.queued} {
		graph["other"].OrderedSets = graph["product"].OrderedSets
		graph["product"].OrderedSets = nil
	}
	e.queued["product"].Title = "产品清单"
	change := e.preview(e.queued["product"], retirement{})
	if !slices.Equal(change.ReviewPageKeys, []string{"A", "B", "C", "D"}) || len(change.BlockedBy) > 0 {
		t.Fatalf("missing owner dependency: %+v", change)
	}
}

func TestBlueprintImpactKeepsPagesBeyondLegacySample(t *testing.T) {
	e := orderPlan(1)
	for i := range 111 {
		e.pages["other"] = append(e.pages["other"], "文档"+strconv.Itoa(i))
	}
	e.queued["other"].Title = "新名称"
	c := e.preview(e.queued["other"], retirement{})
	if c.PageCount != 112 || len(c.ImpactedPageKeys) != 100 || len(c.ReviewPageKeys) != 112 || !slices.Contains(c.ReviewPageKeys, "文档110") {
		t.Fatal("preview truncated")
	}
	e.pages[""] = []string{"保留的普通原稿"}
	model := &meta.MetaSchema{Title: "新类型", SchemaKey: "new", SpaceId: "s"}
	canonicalize(model)
	addition := e.preview(model, retirement{})
	if addition.PageCount != 0 || slices.Contains(addition.ReviewPageKeys, "保留的普通原稿") {
		t.Fatal("new type stole unclassified pages")
	}
}

func TestBlueprintSuspensionProtectsTitlesWithoutDroppingIdentity(t *testing.T) {
	e := orderPlan(1)
	e.pages[""] = []string{"", "原稿"}
	e.pages["product"] = []string{"", "A", ""}
	e.pages["guide"] = []string{"", "C"}
	e.pages["other"] = []string{""}
	e.queued["guide"].Questions[0].Label = "新名称"
	change := e.preview(e.queued["guide"], retirement{})
	if change.PageCount != 1 || change.IndirectPageCount != 2 || !slices.Equal(change.ImpactedPageKeys, []string{"C"}) ||
		!slices.Equal(change.ReviewPageKeys, []string{"A", "C", "原稿"}) {
		t.Fatal("disclosed withheld pages", change)
	}
	take := e.preview(e.queued["other"], retirement{"archive", ""})
	if take.PageCount != 0 || len(take.ExitingPageKeys) != 0 {
		t.Fatal("hidden exit", take)
	}
	e.queued["other"].Kind = "record"
	changed := e.preview(e.queued["other"], retirement{})
	if !strings.Contains(strings.Join(changed.BlockedBy, " "), "已发布页面") {
		t.Fatal("lost the original identity guard", changed)
	}
	e.retired["other"] = retirement{"merge", "guide"}
	p := &publicationPlan{schema: e}
	e.pages["guide"] = []string{"C"}
	if !p.awaitingMergeSources("guide") {
		t.Fatal("a hidden merging source must not be read")
	}
	e.pages["other"] = []string{"D"}
	if p.awaitingMergeSources("guide") {
		t.Fatal("an unrelated hidden type blocked a merge")
	}
}
