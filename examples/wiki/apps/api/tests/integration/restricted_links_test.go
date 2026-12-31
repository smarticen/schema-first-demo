package integration

import (
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestDirectoryLabelsDoNotRevealRestrictedLinks(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "资料", SchemaKey: "help"})
	target := s.source("PRIVATE_861", "OTHER_FROZEN", kind, nil)
	// Entity addresses normalize the title. Check both the canonical
	// address and the original display spelling across all projections.
	const address = "help/private_861.md"
	author := s.source("独立入口", "INFO_548 [[wiki:"+address+"]] [[wiki:"+address+"|独立标签]]", kind, nil)
	s.refresh("succeeded")
	setVisibilityHold(s, target.ID.String(), true)
	assertLabel := func(text string) {
		t.Helper()
		if !strings.Contains(text, "独立标签") || strings.Contains(text, "[[wiki:") || strings.Contains(strings.ToLower(text), "private_861") {
			t.Fatal(text)
		}
	}
	assertLabel(s.read("help/独立入口.md").Summary)
	browse := func(req *wiki.BrowseDirectoryRequest) *wiki.BrowseDirectoryResponse {
		req.SpaceId = s.space
		out, err := s.work.BrowseDirectory(t.Context(), req)
		checkCall(t, err)
		return out
	}
	if hit := browse(&wiki.BrowseDirectoryRequest{NodeType: "*", Query: "PRIVATE_861"}); hit.Total != 0 {
		t.Fatal(hit)
	}
	list := browse(&wiki.BrowseDirectoryRequest{NodeType: "*", Query: "独立标签"})
	if len(list.Items) != 1 {
		t.Fatal(list)
	}
	assertLabel(list.Items[0].Summary)
	h := s.query(&retrieve.SearchKnowledgeRequest{Query: "INFO_548"})
	if len(h.WikiHits) != 1 {
		t.Fatal(h)
	}
	assertLabel(h.WikiHits[0].Snippet)
	if indirect := s.query(&retrieve.SearchKnowledgeRequest{Query: "PRIVATE_861"}); len(indirect.WikiHits) != 0 {
		t.Fatal("lift by a hidden link", indirect)
	}
	// The independent document remains the author's immutable original.
	raw, err := s.work.ReadRawSource(t.Context(), &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: author.ID.String(), Anchor: "p1"})
	checkCall(t, err)
	if !strings.Contains(raw.Content, address) {
		t.Fatal(raw)
	}
	setVisibilityHold(s, target.ID.String(), false)
	if !strings.Contains(s.read("help/独立入口.md").Summary, address) {
		t.Fatal("link did not recover")
	}
}
