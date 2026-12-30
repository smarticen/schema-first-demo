package biz

import (
	"context"
	"slices"
	"strings"

	ops "example.com/wiki/gen/operations"
)

// Source filters accept an individual observation or a connector root.
// Only its current authorized mirrors in this space belong to the family.
func (q *searchSet) sourceSelection(ctx context.Context) error {
	if q.req.SourceId == "" {
		return nil
	}
	var err error
	q.mirrors, err = querySet(ops.SpaceID(q.req.SpaceId).SearchSources(ctx, q.db.Q(ctx), q.req.SourceId))
	return err
}

func (q *searchSet) unavailableVersions(ctx context.Context) error {
	var err error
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
	if unit.Title != r.pageTitle || slices.ContainsFunc(e.Evidence, q.stale) {
		unit.Title = r.pageTitle
		q.scoreVisibleText(r.id, "", e.Text)
	}
	return true
}
