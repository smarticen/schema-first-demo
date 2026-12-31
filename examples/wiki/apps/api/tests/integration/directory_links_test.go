package integration

import (
	"fmt"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestDirectoryVisibleLinksAndExactKeys(t *testing.T) {
	s := example(t)
	typ := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guides"})
	for i := range 7 {
		s.source(fmt.Sprintf("手册%d", i), "示例说明", typ, nil)
	}
	s.refresh("succeeded")
	list := func(req wiki.BrowseDirectoryRequest) *wiki.BrowseDirectoryResponse {
		t.Helper()
		req.SpaceId = s.space
		got, err := s.work.BrowseDirectory(t.Context(), &req)
		checkCall(t, err)
		return got
	}
	pages := list(wiki.BrowseDirectoryRequest{NodeType: "guides"}).Items
	if len(pages) != 7 {
		t.Fatalf("missing publications: %+v", pages)
	}
	origin, archived := pages[6].PageKey, pages[0].PageKey
	for _, dest := range pages[:6] {
		for _, kind := range []string{"relation", "inline"} {
			_, err := s.db.ExecContext(t.Context(), "INSERT INTO page_links(space_id,from_key,to_key,kind) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", s.space, origin, dest.PageKey, kind)
			checkCall(t, err)
		}
	}
	archive := func(key string) {
		t.Helper()
		_, err := s.db.ExecContext(t.Context(), "UPDATE wiki_pages SET archived=1 WHERE space_id=? AND page_key=?", s.space, key)
		checkCall(t, err)
	}
	archive(archived)
	keys := list(wiki.BrowseDirectoryRequest{PageKeys: []string{origin, archived, origin, "not-a-page"}})
	if keys.Total != 1 || len(keys.Items) != 1 || keys.Items[0].PageKey != origin || keys.Items[0].Title != pages[6].Title {
		t.Fatalf("lookup disclosed unavailable titles or multiplied a page: %+v", keys)
	}
	groups := list(wiki.BrowseDirectoryRequest{GroupLinks: true, LinkedFrom: origin})
	if groups.Total != 5 || len(groups.Groups) != 1 || groups.Groups[0].Count != 5 || len(groups.Groups[0].Recent) != 4 {
		t.Fatalf("visible outbound group: %+v", groups)
	}
	all := list(wiki.BrowseDirectoryRequest{LinkedFrom: origin, NodeType: "guides", Limit: 4})
	if all.Total != 5 || len(all.Items) != 4 || all.NextCursor == "" {
		t.Fatalf("unexpected first window: %+v", all)
	}
	for i, recent := range groups.Groups[0].Recent {
		if recent.PageKey != all.Items[i].PageKey || recent.PageKey != pages[i+1].PageKey {
			t.Fatalf("filter before cutting the newest four pages: %+v", recent)
		}
	}
	rest := list(wiki.BrowseDirectoryRequest{LinkedFrom: origin, NodeType: "guides", Limit: 4, Cursor: all.NextCursor})
	if len(rest.Items) != 1 || rest.Items[0].PageKey != pages[5].PageKey || rest.NextCursor != "" {
		t.Fatalf("outbound continuation: %+v", rest)
	}
	back := wiki.BrowseDirectoryRequest{LinkedTo: pages[1].PageKey, GroupLinks: true}
	if refs := list(back); refs.Total != 1 || len(refs.Groups) != 1 || refs.Groups[0].Recent[0].PageKey != origin {
		t.Fatalf("wrong inbound links: %+v", refs)
	}
	s.checkRejectedLinkRequests(origin, all.NextCursor)
	archive(origin)
	for _, req := range []wiki.BrowseDirectoryRequest{
		back, {LinkedFrom: origin, GroupLinks: true}, {LinkedFrom: origin, NodeType: "guides"},
	} {
		if got := list(req); got.Total != 0 || len(got.Groups) != 0 || len(got.Items) != 0 {
			t.Fatalf("archived endpoint exposed neighbors: %+v", got)
		}
	}
}

func (s scenario) checkRejectedLinkRequests(origin, cursor string) {
	s.Helper()
	for _, bad := range []*wiki.BrowseDirectoryRequest{
		{GroupLinks: true}, {GroupLinks: true, LinkedTo: origin, Limit: 1},
		{LinkedFrom: origin, LinkedTo: origin}, {PageKeys: []string{origin}, NodeType: "guides"},
		{PageKeys: make([]string, 101)}, {PageKeys: []string{origin}, Archived: true},
		{LinkedTo: origin, NodeType: "guides", Limit: 4, Cursor: cursor},
	} {
		bad.SpaceId = s.space
		if _, err := s.work.BrowseDirectory(s.Context(), bad); err == nil {
			s.Fatalf("invalid link request accepted: %+v", bad)
		}
	}
}
