package biz

import (
	"context"
	"maps"
	"slices"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

// Each frontier is one batched query, not one call per neighbor. The two
// indexed paths meet at a current visible edge, and both endpoints must
// remain deliverable before expansion into the following hop.
func (work *Workspace) graphIncident(ctx context.Context, space string, frontier []string) ([]Edge, error) {
	return collect(readRows(work.store.Q(ctx).GraphIncident(ctx, queries.GraphIncidentParams{
		Frontier:  string(definitionJSON(frontier)),
		SpaceID:   space,
		SpaceID_2: space,
		SpaceID_3: space,
	})), func(record queries.GraphIncidentRow) (Edge, error) {
		var edge Edge
		edge.From, edge.To, edge.Kind = record.FromKey, record.ToKey, record.Kind
		return edge, nil
	})
}

func (work *Workspace) loadGraph(ctx context.Context, req *wiki.SpaceGraphRequest) (*graphIndex, error) {
	if req.CenterId == "" {
		return work.wholeGraph(ctx, req.SpaceId)
	}
	key, err := stringOr(gen.ErrWikiPageNotFound)(ops.SpaceID(req.SpaceId).GraphCenter(ctx, work.store.Q(ctx), req.CenterId))
	if err != nil {
		return nil, err
	}
	return work.localGraph(ctx, req.SpaceId, key, max(req.Hops, 1))
}

func (work *Workspace) localGraph(ctx context.Context, space, key string, hops int32) (*graphIndex, error) {
	index := newGraphIndex()
	included := map[string]bool{key: true}
	frontier := []string{key}
	// One final incident pass measures true degree before filtering. It
	// does not extend the set whose titles may be returned to the reader.
	for depth := int32(0); depth <= hops && len(frontier) != 0; depth++ {
		edges, err := work.graphIncident(ctx, space, frontier)
		if err != nil {
			return nil, err
		}
		var next []string
		for _, edge := range edges {
			index.link(edge)
			if depth == hops {
				continue
			}
			for _, v := range [...]string{edge.From, edge.To} {
				if !included[v] {
					included[v] = true
					next = append(next, v)
				}
			}
		}
		frontier = next
	}
	err := work.exactPages(ctx, space, slices.Collect(maps.Keys(included)), func(page *wiki.PageListing, _ []byte) {
		index.add(page.Id, page.PageKey, page.SchemaId, page.Title, page.Quality)
	})
	return index, err
}

func (work *Workspace) wholeGraph(ctx context.Context, space string) (*graphIndex, error) {
	index := newGraphIndex()
	included := map[string]bool{}
	err := readRows(work.store.Q(ctx).GraphVertices(ctx, space)).each(func(record queries.GraphVerticesRow) error {
		included[record.PageKey] = true
		index.add(record.ID, record.PageKey, record.SchemaID, record.Title, record.Quality)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = readRows(work.store.Q(ctx).Edges(ctx, space)).each(func(record queries.EdgesRow) error {
		var edge Edge
		edge.From, edge.To, edge.Kind = record.FromKey, record.ToKey, record.Kind
		if included[edge.From] && included[edge.To] {
			index.link(edge)
		}
		return nil
	})
	return index, err
}
