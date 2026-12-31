package biz

import (
	"context"
	"slices"
	"strings"

	ops "example.com/wiki/internal/operations"
)

// Source filters accept an individual observation or a connector root.
// Only its current authorized mirrors in this space belong to the family.
func (q *searchSet) sourceSelection(ctx context.Context) error {
	var err error
	if q.req.SourceId != "" {
		q.mirrors, err = querySet(ops.SpaceID(q.req.SpaceId).SearchSources(ctx, q.db.Q(ctx), q.req.SourceId))
		if err != nil {
			return err
		}
	}
	q.unavailable, err = querySet(q.db.Q(ctx).UnavailableReferences(ctx, q.req.SpaceId))
	return err
}

func (q *searchSet) stale(ref string) bool {
	version, _, _ := strings.Cut(ref, "#")
	return q.unavailable[version]
}

// A mixed page may still have useful entries, but an earlier combined
// title or embedding must never confer relevance on those entries.
func (q *searchSet) recheckFragment(r indexRow, unit *fragment) bool {
	e := unit.Entry
	if !retainScopes(e, q.stale) {
		return false
	}
	if unit.Title != r.PageTitle || slices.ContainsFunc(e.Evidence, q.stale) {
		unit.Title = r.PageTitle
		q.scoreVisibleText(r.ID, "", e.Text)
	}
	return true
}
