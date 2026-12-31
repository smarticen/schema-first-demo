package integration

import (
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestScopedGraphWindowsAndHiddenBridge(t *testing.T) {
	s := example(t)
	guides := s.schema(&domain.MetaSchema{Title: "观察", SchemaKey: "guides"})
	products := s.schema(&domain.MetaSchema{Title: "对象", SchemaKey: "products"})
	s.source("起点", "示例甲", guides, nil)
	s.source("终点", "示例乙", guides, nil)
	s.source("孤岛", "示例丙", guides, nil)
	s.source("桥梁", "示例丁", products, nil)
	s.refresh("succeeded")
	pages := map[string]*domain.WikiPage{}
	for _, p := range s.pages() {
		pages[p.Title] = p
	}
	for _, name := range []string{"起点", "终点", "孤岛", "桥梁"} {
		if pages[name] == nil {
			t.Fatal("missing page", name, pages)
		}
	}
	start, end, alone, middle := pages["起点"], pages["终点"], pages["孤岛"], pages["桥梁"]
	link := func(from, to, kind string) {
		t.Helper()
		_, err := s.db.ExecContext(t.Context(), "INSERT INTO page_links(space_id,from_key,to_key,kind) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", s.space, from, to, kind)
		checkCall(t, err)
	}
	link(start.PageKey, middle.PageKey, "relation")
	link(end.PageKey, middle.PageKey, "inline")
	link(alone.PageKey, alone.PageKey, "inline")
	link(alone.PageKey, "missing", "inline")
	read := func(req wiki.SpaceGraphRequest) *wiki.SpaceGraphResponse {
		t.Helper()
		req.SpaceId = s.space
		got, err := s.work.SpaceGraph(t.Context(), &req)
		checkCall(t, err)
		return got
	}
	// Historical clients receive the full edge list, not a truncated graph.
	if old := read(wiki.SpaceGraphRequest{}); len(old.Edges) < 4 || len(old.Nodes) > 0 {
		t.Fatal("legacy graph changed", old)
	}
	center := start.ID.String()
	full := read(wiki.SpaceGraphRequest{Limit: 10, Highlight: "isolated", HiddenTypes: []string{products.ID.String()}})
	if full.Highlighted != 1 || full.Matching != 3 || full.Nodes[0].Id != alone.ID.String() || len(full.Edges) != 0 {
		t.Fatal(full)
	}
	local := read(wiki.SpaceGraphRequest{CenterId: center, Hops: 1, Limit: 1})
	if local.Matching != 2 || len(local.Nodes) != 1 || local.Nodes[0].Id != center || len(local.Edges) != 0 {
		t.Fatal(local)
	}
	two := read(wiki.SpaceGraphRequest{CenterId: center, Hops: 2})
	if two.Matching != 3 || len(two.Edges) != 2 || len(two.Nodes) != 3 {
		t.Fatal(two)
	}
	filtered := read(wiki.SpaceGraphRequest{CenterId: center, Hops: 2, Query: "终点", HiddenTypes: []string{products.ID.String()}})
	if filtered.Matching != 1 || filtered.Nodes[0].Id != end.ID.String() || len(filtered.Edges) > 0 {
		t.Fatal(filtered)
	}
	refs, err := s.work.GetPageGraph(t.Context(), &wiki.GetPageGraphRequest{Id: center})
	checkCall(t, err)
	if len(refs.Edges) != 1 || refs.Edges[0].ToPageKey != middle.PageKey {
		t.Fatal("unexpected incident edges", refs)
	}
	_, err = s.db.ExecContext(t.Context(), "UPDATE wiki_pages SET archived=1 WHERE id=?", middle.ID.String())
	checkCall(t, err)
	after := read(wiki.SpaceGraphRequest{CenterId: center, Hops: 2, Highlight: "isolated"})
	if after.Matching != 1 || after.Highlighted != 1 || len(after.Edges) > 0 {
		t.Fatal("hidden page bridged the traversal", after)
	}
	for _, req := range []*wiki.SpaceGraphRequest{
		{CenterId: middle.ID.String()}, {CenterId: "missing"}, {Hops: 3}, {Limit: 301}, {Highlight: "unknown"},
	} {
		req.SpaceId = s.space
		if _, err = s.work.SpaceGraph(t.Context(), req); err == nil {
			t.Fatalf("invalid request accepted %+v", req)
		}
	}
}
