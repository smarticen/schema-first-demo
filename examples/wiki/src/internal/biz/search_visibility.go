package biz

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
)

// Source filters accept an individual observation or a connector root.
// Only its current authorized mirrors in this space belong to the family.
func (q *searchSet) sourceSelection(ctx context.Context) error {
	if q.req.SourceId == "" {
		return nil
	}
	q.mirrors = map[string]bool{}
	return each(ctx, q.db, gen.QuerySearchSources, func(row *sql.Rows) error {
		var id string
		if err := row.Scan(&id); err != nil {
			return err
		}
		q.mirrors[id] = true
		return nil
	}, q.req.SpaceId, q.req.SourceId)
}

func (q *searchSet) unavailableVersions(ctx context.Context) error {
	q.unavailable = map[string]bool{}
	return each(ctx, q.db, gen.QueryUnavailableReferences, func(row *sql.Rows) error {
		var ref string
		if err := row.Scan(&ref); err != nil {
			return err
		}
		q.unavailable[ref] = true
		return nil
	}, q.req.SpaceId)
}

func (q *searchSet) stale(ref string) bool {
	version, _, _ := strings.Cut(ref, "#")
	return q.unavailable[version]
}

// A mixed page may still have useful entries, but an earlier combined
// title or embedding must never confer relevance on those entries.
func (q *searchSet) recheckFragment(r indexRow, unit *fragment) bool {
	e := unit.Entry
	if len(e.Scopes) > 0 {
		e.Scopes = slices.DeleteFunc(e.Scopes, func(s *scope) bool {
			return s == nil || slices.ContainsFunc(s.ContextEvidence, q.stale)
		})
		if len(e.Scopes) == 0 {
			return false
		}
	}
	if unit.Title != r.pageTitle || slices.ContainsFunc(e.Evidence, q.stale) {
		unit.Title = r.pageTitle
		q.scoreVisibleText(r.id, "", e.Text)
	}
	return true
}
