package biz

import (
	"database/sql"
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestLiteralMentionsPreserveOriginalByteRanges(t *testing.T) {
	var index mentionNode
	index.add("🧭", "short")
	index.add("🧭方向", "north")
	index.add("🧭方向", "south")
	index.add("🧭方向", "north")
	index.add("💠e\u0301", "accent")
	index.add("\xff", "invalid")
	original := "🧭方向，💠e\u0301；\xfe 🧭 �"
	want := "🧭方向，[[wiki:accent|💠e\u0301]]；[[wiki:invalid|\xfe]] [[wiki:short|🧭]] [[wiki:invalid|�]]"
	if got := index.link(original, ""); got != want {
		t.Fatalf("rendered %q, want %q", got, want)
	}
}

func TestReuseChecksFrozenVersionsAndDetachesPriorEntries(t *testing.T) {
	prev := &domain.WikiPage{Quality: "current", SourceRefs: []string{"s@1#p1", "s@1#p2"}, Entries: definitionJSON([]*entry{{Text: "linked", Support: []*wiki.EvidenceGroup{{Excerpt: "literal"}}}})}
	c := &candidate{previous: prev, page: &domain.WikiPage{}, documents: []inputDocument{{snap: Snapshot{ID: "s", Cursor: "1"}, previous: Publication{ID: prev.ID.String()}, reuse: true}}}
	p := planFor("demo", &evolution{})
	if err := p.prepare(c); err != nil || !c.reused || c.entries[0].Text != "literal" {
		t.Fatalf("expected reuse of same revision, err %v", err)
	}
	c.entries[0].Support[0].Excerpt = "changed"
	if c.oldEntries[0].Text != "linked" || c.oldEntries[0].Support[0].Excerpt != "literal" {
		t.Fatal("prior publication was mutated")
	}
	c.documents[0].snap.Cursor = "2"
	if c.reusable() {
		t.Fatal("reused a different observation")
	}
}

func TestReplayedObservationsKeepOnlySurvivingEvidence(t *testing.T) {
	c := &candidate{page: &domain.WikiPage{}, schema: &blueprint{Properties: []*property{{Key: "name"}}},
		facts: []*wiki.AttributeFact{{Key: "name", Value: "first", Evidence: []string{"a@1#p1"}, Comparison: "exact"},
			{Key: "name", Value: "second", Evidence: []string{"b@1#p1", "b@1#p2"}}}}
	p := new(publicationPlan)
	p.rebuildFields(c)
	if len(p.issues) != 1 || !slices.Equal(p.issues[0].Evidence, []string{"a@1#p1", "b@1#p1"}) {
		t.Fatal("unexpected conflict", p.issues)
	}
	if !c.stripFacts(func(ref string) bool { return ref == "a@1#p1" }) {
		t.Fatal("missed withdrawal")
	}
	c.rebuildPendingFields()
	if c.page.Attributes["name"] != "second" || len(c.page.Comparisons) != 0 || c.page.Quality != "pending" {
		t.Fatal(c.page)
	}
}

func TestQueryMapDiscardsFailedRead(t *testing.T) {
	result, err := queryMap(readRows([]string{"partial"}, sql.ErrNoRows), func(s string) (string, bool) { return s, true })
	if err != sql.ErrNoRows || len(result) != 0 {
		t.Fatalf("got %v, %v", result, err)
	}
}
