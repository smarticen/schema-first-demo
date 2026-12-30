package biz

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type graphPage struct {
	node    *wiki.GraphNode
	quality string
	rank    int
}

// The local index may retain edges to the next layer for degree only.
// No vertex or edge outside the selected, authorized window is serialized.
type graphIndex struct {
	pages     []*graphPage
	neighbors map[string]map[string]bool
	edges     map[Edge]bool
}

func newGraphIndex() *graphIndex {
	return &graphIndex{neighbors: map[string]map[string]bool{}, edges: map[Edge]bool{}}
}

func (g *graphIndex) add(id, key, schema, title, quality string) {
	node := &wiki.GraphNode{Id: id, PageKey: key, SchemaId: schema, Title: title}
	g.pages = append(g.pages, &graphPage{node: node, quality: quality})
}

func (g *graphIndex) link(e Edge) {
	if e.From == e.To || g.edges[e] {
		return
	}
	g.edges[e] = true
	if g.neighbors[e.From] == nil {
		g.neighbors[e.From] = map[string]bool{}
	}
	if g.neighbors[e.To] == nil {
		g.neighbors[e.To] = map[string]bool{}
	}
	g.neighbors[e.From][e.To] = true
	g.neighbors[e.To][e.From] = true
}

func (g *graphIndex) mark(req *wiki.SpaceGraphRequest, conflicts map[string]bool) ([]*graphPage, int) {
	hidden := make(map[string]bool)
	for _, id := range req.HiddenTypes {
		hidden[id] = true
	}
	query := strings.ToLower(strings.TrimSpace(req.Query))
	var visible []*graphPage
	var count int
	contextKeys := map[string]bool{}
	for _, page := range g.pages {
		n := page.node
		if hidden[cmp.Or(n.SchemaId, "sources")] || !strings.Contains(strings.ToLower(n.Title), query) {
			continue
		}
		visible = append(visible, page)
		n.Highlighted = (req.Highlight == "isolated" && len(g.neighbors[n.PageKey]) == 0) ||
			(req.Highlight == "conflict" && (page.quality == "conflict" || conflicts[n.PageKey]))
		if n.Highlighted {
			count++
			maps.Copy(contextKeys, g.neighbors[n.PageKey])
		}
	}
	for _, page := range visible {
		page.rank = graphRank(page.node, req.CenterId, contextKeys)
	}
	return visible, count
}

func graphRank(n *wiki.GraphNode, center string, contextKeys map[string]bool) int {
	switch {
	case n.Id == center:
		return 3
	case n.Highlighted:
		return 2
	case contextKeys[n.PageKey]:
		return 1
	default:
		return 0
	}
}

func (g *graphIndex) window(req *wiki.SpaceGraphRequest, conflicts map[string]bool) *wiki.SpaceGraphResponse {
	visible, marked := g.mark(req, conflicts)
	// Both counts describe the full authorized set before the display limit.
	// Refuse an unrepresentable result rather than returning a wrapped count.
	total := len(visible)
	if total > math.MaxInt32 || marked < 0 || marked > math.MaxInt32 {
		return nil
	}
	out := &wiki.SpaceGraphResponse{Matching: int32(total), Highlighted: int32(marked)}
	// Keep the directory's updated_at/id order for ties.
	slices.SortStableFunc(visible, func(a, b *graphPage) int {
		if d := cmp.Compare(b.rank, a.rank); d != 0 {
			return d
		}
		return cmp.Compare(len(g.neighbors[b.node.PageKey]), len(g.neighbors[a.node.PageKey]))
	})
	limit := int(req.Limit)
	if limit == 0 {
		limit = 120
		if req.CenterId != "" {
			limit = 30
		}
	}
	selected := map[string]bool{}
	for _, page := range visible[:min(limit, len(visible))] {
		out.Nodes = append(out.Nodes, page.node)
		selected[page.node.PageKey] = true
	}
	for e := range g.edges {
		if selected[e.From] && selected[e.To] {
			out.Edges = append(out.Edges, &wiki.PageEdge{FromPageKey: e.From, ToPageKey: e.To, Relation: e.Kind})
		}
	}
	slices.SortFunc(out.Edges, func(a, b *wiki.PageEdge) int {
		return cmp.Or(strings.Compare(b.Relation, a.Relation), strings.Compare(a.FromPageKey, b.FromPageKey), strings.Compare(a.ToPageKey, b.ToPageKey))
	})
	return out
}

// Use the same current conflict determination as the governance panel.
// No evidence, issue details or archived labels are exposed by the graph.
func (work *Workspace) graphConflicts(ctx context.Context, space string) (map[string]bool, error) {
	types, err := publishedDefinitions(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	report := &meta.InspectGovernanceResponse{}
	if err = work.readHealth(ctx, space, types, report); err != nil {
		return nil, err
	}
	conflicts := map[string]bool{}
	for _, issue := range report.Issues {
		if issue.Kind == "conflict" && issue.PageKey != "" {
			conflicts[issue.PageKey] = true
		}
	}
	return conflicts, nil
}

func legacyGraph(req *wiki.SpaceGraphRequest) bool {
	return req.CenterId == "" && req.Limit == 0 && req.Hops == 0 && req.Highlight == "" && req.Query == "" && len(req.HiddenTypes) == 0
}

func (work *Workspace) graphWindow(ctx context.Context, req *wiki.SpaceGraphRequest) (*wiki.SpaceGraphResponse, error) {
	if req.Limit < 0 || req.Limit > 300 || req.Hops < 0 || req.Hops > 2 {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	switch req.Highlight {
	case "", "conflict", "isolated":
	default:
		return nil, gen.ErrWikiPageInvalidArgument
	}
	var out *wiki.SpaceGraphResponse
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.check(ctx, req.SpaceId); err != nil {
			return err
		}
		index, err := work.loadGraph(ctx, req)
		if err != nil {
			return err
		}
		var conflicts map[string]bool
		if req.Highlight == "conflict" {
			conflicts, err = work.graphConflicts(ctx, req.SpaceId)
			if err != nil {
				return err
			}
		}
		out = index.window(req, conflicts)
		if out == nil {
			return invalid("匹配的页面过多，请缩小关系图范围")
		}
		return nil
	})
	return out, err
}
