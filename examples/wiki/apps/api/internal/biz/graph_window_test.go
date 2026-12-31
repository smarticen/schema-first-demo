package biz

import (
	"fmt"
	"slices"
	"testing"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

// These were once browser-side assertions. Ranking must now run before the
// graph leaves the server, without loading 10,001 catalog entries into D3.
func TestGraphTenThousandConflictWindow(t *testing.T) {
	index := newGraphIndex()
	for i := range 10000 {
		id := fmt.Sprint(i)
		index.add(id, "wiki/"+id+".md", "guide", "标题"+id, "current")
	}
	index.add("old", "wiki/old.md", "guide", "历史", "conflict")
	for i := range 500 {
		index.link(Edge{"wiki/0.md", fmt.Sprintf("wiki/%d.md", i+1), "inline"})
	}
	index.link(Edge{"wiki/9999.md", "wiki/8888.md", "relation"})
	out := index.window(&wiki.SpaceGraphRequest{Limit: 4, Highlight: "conflict"}, map[string]bool{"wiki/9999.md": true})
	if out.Matching != 10001 || out.Highlighted != 2 || len(out.Nodes) != 4 {
		t.Fatal(out)
	}
	var ids []string
	for i, v := range out.Nodes {
		ids = append(ids, v.Id)
		if v.Highlighted != (i < 2) {
			t.Fatalf("highlight mismatch: %+v", v)
		}
	}
	if !slices.Equal(ids, []string{"9999", "old", "8888", "0"}) || index.pages[0].node.Id != "0" {
		t.Fatal(ids)
	}
	if len(out.Edges) != 1 || out.Edges[0].Relation != "relation" {
		t.Fatal("unselected edge exposed", out.Edges)
	}
}

func TestGraphIsolationPrecedesViewFilters(t *testing.T) {
	g := newGraphIndex()
	for _, key := range []string{"start", "end", "alone"} {
		g.add(key, key, "guide", key, "current")
	}
	g.add("middle", "middle", "product", "middle", "current")
	g.link(Edge{"start", "middle", "relation"})
	g.link(Edge{"end", "middle", "inline"})
	g.link(Edge{"alone", "alone", "inline"})
	got := g.window(&wiki.SpaceGraphRequest{HiddenTypes: []string{"product"}, Highlight: "isolated"}, nil)
	if got.Matching != 3 || got.Highlighted != 1 || got.Nodes[0].Id != "alone" || len(got.Edges) != 0 {
		t.Fatal(got)
	}
}
