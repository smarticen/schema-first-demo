package biz

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Each frontier is one batched query, not one call per neighbor. The two
// indexed paths meet at a current visible edge, and both endpoints must
// remain deliverable before expansion into the following hop.
func (work *Workspace) graphIncident(ctx context.Context, space string, frontier []string) ([]Edge, error) {
	var edges []Edge
	err := each(ctx, work.store, gen.QueryGraphIncident, func(row *sql.Rows) error {
		var edge Edge
		if err := row.Scan(&edge.From, &edge.To, &edge.Kind); err != nil {
			return err
		}
		edges = append(edges, edge)
		return nil
	}, string(definitionJSON(frontier)), space, space, space)
	return edges, err
}

func (work *Workspace) loadGraph(ctx context.Context, req *wiki.SpaceGraphRequest) (*graphIndex, error) {
	if req.CenterId == "" {
		return work.wholeGraph(ctx, req.SpaceId)
	}
	var key string
	err := work.store.One(ctx, gen.QueryGraphCenter, req.SpaceId, req.CenterId).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, gen.ErrWikiPageNotFound
	}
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
	err := each(ctx, work.store, gen.QueryGraphVertices, func(row *sql.Rows) error {
		var id, key, schema, title, quality string
		if err := row.Scan(&id, &key, &schema, &title, &quality); err != nil {
			return err
		}
		included[key] = true
		index.add(id, key, schema, title, quality)
		return nil
	}, space)
	if err != nil {
		return nil, err
	}
	err = each(ctx, work.store, gen.QueryEdges, func(row *sql.Rows) error {
		var edge Edge
		if err := row.Scan(&edge.From, &edge.To, &edge.Kind); err != nil {
			return err
		}
		if included[edge.From] && included[edge.To] {
			index.link(edge)
		}
		return nil
	}, space)
	return index, err
}
