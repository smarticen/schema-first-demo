package biz

import "testing"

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
