package biz

import (
	"context"

	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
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
		if f.ValueType == "enum" || literalProperty(f) {
			return "$." + name, value
		}
	}
	return "", ""
}

func (work *Workspace) facetValues(ctx context.Context, req *wiki.BrowseDirectoryRequest, id, path, wanted string) ([]string, bool, error) {
	var values []string
	var count int
	err := readRows(work.store.Q(ctx).DirectoryFacetValues(ctx, queries.DirectoryFacetValuesParams{
		AttributePath: path,
		SpaceID:       req.SpaceId,
		Archived:      storedFlag(req.Archived),
		SchemaID:      id,
		Limit:         facetDictionaryLimit + 1,
	})).each(func(record queries.DirectoryFacetValuesRow) error {

		count++
		if record.Valid && attributeMatches(record.Raw, wanted) {
			values = append(values, record.Raw)
		}
		return nil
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
	var ids string
	directoryFacetSelectionRow, err := work.store.Q(ctx).DirectoryFacetSelection(ctx, queries.DirectoryFacetSelectionParams{
		SpaceID:        req.SpaceId,
		Archived:       storedFlag(req.Archived),
		SchemaID:       order.id,
		AttributePath:  path,
		SelectedValues: string(definitionJSON(values)),
		BeforeTime:     stamp,
		BeforeID:       order.last,
		Limit:          int64(order.limit + 1),
	})
	if err == nil {
		out.Total, ids = int32(directoryFacetSelectionRow.Count), directoryFacetSelectionRow.JsonGroupArray
	}
	if err != nil {
		return true, err
	}
	accept := func(page *wiki.PageListing, _ []byte) { appendListing(out, page, order.binding, order.limit) }
	return true, readRows(work.store.Q(ctx).DirectorySelection(ctx, queries.DirectorySelectionParams{
		SpaceID:  req.SpaceId,
		Archived: storedFlag(req.Archived),
		PageIds:  ids,
	})).each(readListings[queries.DirectorySelectionRow](accept))
}
