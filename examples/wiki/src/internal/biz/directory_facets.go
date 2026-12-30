package biz

import (
	"context"
	"database/sql"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Match each distinct stored value with the same predicate used by the
// detailed listing. SQL selects exact encoded values, never splits a label
// or infers a relationship. A high-cardinality column or any dependency
// goes through the full evaluator instead.
const facetDictionaryLimit = 128

func simpleFacet(req *wiki.BrowseDirectoryRequest, t *blueprint) (key, wanted string) {
	if t == nil || req.Query != "" || linkTarget(req) != "" || len(req.Filters) != 1 {
		return "", ""
	}
	for name, value := range req.Filters {
		f := propertyByKey(t, name)
		if f == nil || f.Applicability || f.OwnerRelation != "" || f.RefRelationProp != "" || !keySyntax.MatchString(name) {
			return "", ""
		}
		switch f.ValueType {
		case "text", "enum", "date":
			return "$." + name, value
		}
	}
	return "", ""
}

func (work *Workspace) facetValues(ctx context.Context, req *wiki.BrowseDirectoryRequest, id, path, wanted string) ([]string, bool, error) {
	var values []string
	var count int
	err := each(ctx, work.store, gen.QueryDirectoryFacetValues, func(row *sql.Rows) error {
		var encoded sql.NullString
		if err := row.Scan(&encoded); err != nil {
			return err
		}
		count++
		if encoded.Valid && attributeMatches(encoded.String, wanted) {
			values = append(values, encoded.String)
		}
		return nil
	}, path, req.SpaceId, req.Archived, id, facetDictionaryLimit+1)
	return values, count <= facetDictionaryLimit, err
}

func (work *Workspace) facetWindow(ctx context.Context, req *wiki.BrowseDirectoryRequest, t *blueprint, out *wiki.BrowseDirectoryResponse, order directoryOrder) (bool, error) {
	path, wanted := simpleFacet(req, t)
	if path == "" {
		return false, nil
	}
	values, small, err := work.facetValues(ctx, req, order.id, path, wanted)
	if err != nil || !small || len(values) == 0 {
		return small, err
	}
	stamp, err := work.directoryBoundary(ctx, req, order.last)
	if err != nil {
		return true, err
	}
	var ids string
	err = work.store.One(ctx, gen.QueryDirectoryFacetSelection, req.SpaceId, req.Archived, order.id, path, string(definitionJSON(values)), stamp, order.last, order.limit+1).Scan(&out.Total, &ids)
	if err != nil {
		return true, err
	}
	accept := func(page *wiki.PageListing, _ []byte) { appendListing(out, page, order.binding, order.limit) }
	return true, each(ctx, work.store, gen.QueryDirectorySelection, readListings(accept), req.SpaceId, req.Archived, ids)
}
