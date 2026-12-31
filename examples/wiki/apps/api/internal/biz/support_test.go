package biz

import (
	"slices"
	"testing"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestConjunctiveProofCannotBeSplit(t *testing.T) {
	const a, b, c = "a@1#p1", "b@2#p3", "c@4#p2"
	const imageA, imageC = "a~7@1#p1", "c~2@4#p2"
	e := &entry{Evidence: []string{a, b, c}, MediaRefs: []string{imageA, imageC},
		Support: []*wiki.EvidenceGroup{{Required: []string{a, b}}, {Required: []string{c}}}}
	lost := func(s string) bool { return s == b }
	if !remainingSupport(e, lost) || !slices.Equal(e.Evidence, []string{c}) || !slices.Equal(e.MediaRefs, []string{imageC}) {
		t.Fatal(e)
	}
	if remainingSupport(e, func(s string) bool { return s == c }) {
		t.Fatal("incomplete proof survives")
	}
}

func TestPublishOnlyCompleteSupport(t *testing.T) {
	const ref = "a@1#p1"
	e := &entry{Text: "取样", Evidence: []string{ref}}
	p := &publicationPlan{frozen: map[string]Snapshot{"a": {ID: "a", Cursor: "1", Content: "取样"}}}
	for _, bad := range [][]*wiki.EvidenceGroup{
		nil, {nil}, {{Required: nil, Excerpt: e.Text}},
		{{Required: []string{"b@2#p3"}, Excerpt: e.Text}},
		{{Required: []string{ref}, Excerpt: "未出现的原文"}},
	} {
		e.Support = bad
		if err := p.verifyGroups(e); err == nil {
			t.Fatal("unverifiable support accepted", bad)
		}
	}
	e.Support = []*wiki.EvidenceGroup{{Required: []string{ref}, Excerpt: e.Text}}
	if err := p.verifyGroups(e); err != nil {
		t.Fatal(err)
	}
	e.Evidence = append(e.Evidence, "a@1#p2")
	if err := p.verifyGroups(e); err == nil {
		t.Fatal("orphan citation")
	}
}
