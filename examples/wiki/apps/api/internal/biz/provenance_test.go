package biz

import (
	"slices"
	"testing"
)

func TestEqualParagraphsUseLastDistinctVersion(t *testing.T) {
	source := []string{"z@1#p1", "b@3#p1", "z@1#p2"}
	if !slices.Equal(versionsInOrder(source), []string{"z@1", "b@3"}) ||
		!slices.Equal(distinctVersions(source), []string{"b@3", "z@1"}) {
		t.Fatal("citation precedence must be independent of the sorted version inventory")
	}
	refs, err := Cite("same", Snapshot{ID: "z", Cursor: "1", Content: "same"}, Snapshot{ID: "b", Cursor: "3", Content: "same"})
	if err != nil || !slices.Equal(refs, []string{"b@3#p1"}) {
		t.Fatal(refs, err)
	}
}

func TestParagraphSources(test *testing.T) {
	first := Snapshot{ID: "first", Cursor: "1", Content: "intro\n\nfirst paragraph"}
	second := Snapshot{ID: "second", Cursor: "2", Content: "second paragraph"}
	refs, err := Cite("second paragraph\n\nfirst paragraph", first, second)
	if err != nil || len(refs) != 2 || refs[0] != "second@2#p1" || refs[1] != "first@1#p2" {
		test.Fatal(refs, err)
	}
	if _, err = Cite("intro\n\nunverified", first); err == nil {
		test.Fatal("unmatched paragraph accepted")
	}
	if body, err := first.Section("p2"); err != nil || body != "first paragraph" {
		test.Fatal(body, err)
	}
}
