package biz

import (
	"context"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

// Match each distinct stored value with the same predicate used by the
// detailed listing. SQL selects exact encoded values, never splits a label
// or infers a relationship. A high-cardinality column or any dependency
// goes through the full evaluator instead.
const facetDictionaryLimit = 128

func independentFacet(f *property) bool {
	return f != nil && !f.Applicability && f.OwnerRelation == "" && f.RefRelationProp == "" &&
		(f.ValueType == "enum" || literalProperty(f))
}

func simpleFacet(req *wiki.BrowseDirectoryRequest, t *blueprint) (key, wanted string) {
	if t == nil || req.Query != "" || linkTarget(req) != "" || len(req.Filters) != 1 {
		return "", ""
	}
	for name, value := range req.Filters {
		if keySyntax.MatchString(name) && independentFacet(propertyByKey(t, name)) {
			return "$." + name, value
		}
	}
	return "", ""
}

func (work *Workspace) facetValues(ctx context.Context, req *wiki.BrowseDirectoryRequest, id, path, wanted string) ([]string, bool, error) {
	var values []string
	var count int
	facet := ops.SpaceID(req.SpaceId).SchemaID(id).Archived(storedFlag(req.Archived)).
		AttributePath(path).Limit(facetDictionaryLimit + 1)
	rows := readRows(facet.DirectoryFacetValues(ctx, work.store.Q(ctx)))
	err := rows.visit(func(record queries.DirectoryFacetValuesRow) {
		count++
		if record.Valid && attributeMatches(record.Raw, wanted) {
			values = append(values, record.Raw)
		}
	})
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
	row, err := work.store.Q(ctx).DirectoryFacetSelection(ctx, queries.DirectoryFacetSelectionParams{
		SpaceID:        req.SpaceId,
		Archived:       storedFlag(req.Archived),
		SchemaID:       order.id,
		AttributePath:  path,
		SelectedValues: definitionText(values),
		BeforeTime:     stamp,
		BeforeID:       order.last,
		Limit:          int64(order.limit + 1),
	})
	out.Total, err = queryCount(row.Count, err)
	if err != nil {
		return true, err
	}
	accept := func(page *wiki.PageListing, _ []byte) { appendListing(out, page, order.binding, order.limit) }
	selected := ops.SpaceID(req.SpaceId).PageIds(row.JsonGroupArray)
	return true, readRows(selected.DirectorySelection(ctx, work.store.Q(ctx), storedFlag(req.Archived))).
		each(readListings[queries.DirectorySelectionRow](accept))
}
