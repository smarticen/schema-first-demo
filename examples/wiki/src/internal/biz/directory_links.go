package biz

import (
	"cmp"
	"context"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

func linkTarget(req *wiki.BrowseDirectoryRequest) string {
	return cmp.Or(req.LinkedTo, req.LinkedFrom)
}

func overviewRequest(req *wiki.BrowseDirectoryRequest) bool {
	return req.NodeType == "" && !req.Archived && linkTarget(req) == "" &&
		req.Query == "" && len(req.Filters) == 0 && req.Cursor == ""
}

// Link windows and exact lookups have their own bounds and cannot be paged.
func exclusiveWindow(req *wiki.BrowseDirectoryRequest) bool {
	return req.NodeType == "" && req.Cursor == "" && len(req.Filters) == 0 &&
		req.Query == "" && !req.Archived && !req.IncludeRecent && req.Limit == 0
}

func (work *Workspace) exactPages(ctx context.Context, space string, keys []string, accept func(*wiki.PageListing, []byte)) error {
	return readRows(ops.SpaceID(space).DirectoryPageKeys(ctx, work.store.Q(ctx), string(definitionJSON(keys)))).each(readListings[queries.DirectoryPageKeysRow](accept))
}

func (work *Workspace) keyWindow(ctx context.Context, req *wiki.BrowseDirectoryRequest, out *wiki.BrowseDirectoryResponse) error {
	if !exclusiveWindow(req) || len(req.PageKeys) > 100 || req.GroupLinks || linkTarget(req) != "" {
		return gen.ErrWikiPageInvalidArgument
	}
	return work.exactPages(ctx, req.SpaceId, req.PageKeys, func(page *wiki.PageListing, _ []byte) {
		out.Items = append(out.Items, page)
		out.Total++
	})
}

// Check both endpoints in the same transaction. The indexed edge set may
// still contain links from a now-archived or no longer readable page.
func (work *Workspace) directoryLinkMode(ctx context.Context, req *wiki.BrowseDirectoryRequest, out *wiki.BrowseDirectoryResponse) (bool, error) {
	if len(req.PageKeys) != 0 {
		return true, work.keyWindow(ctx, req, out)
	}
	if req.GroupLinks && (!exclusiveWindow(req) || linkTarget(req) == "") {
		return true, gen.ErrWikiPageInvalidArgument
	}
	if linkTarget(req) == "" {
		return false, nil
	}
	if req.Archived || (req.LinkedTo != "" && req.LinkedFrom != "") {
		return true, gen.ErrWikiPageInvalidArgument
	}
	visible := false
	err := work.exactPages(ctx, req.SpaceId, []string{linkTarget(req)}, func(_ *wiki.PageListing, _ []byte) {
		visible = true
	})
	return !visible, err
}

func listingParams(req *wiki.BrowseDirectoryRequest, id string) queries.ListingParams {
	return queries.ListingParams{
		IncludeEntries: len(req.Filters) > 0,
		SpaceID:        req.SpaceId,
		Archived:       storedFlag(req.Archived),
		FilterSchema:   id,
		SchemaID:       id,
		LinkedTo:       req.LinkedTo,
		BacklinkSpace:  req.SpaceId,
		ToKey:          req.LinkedTo,
		LinkedFrom:     req.LinkedFrom,
		OutboundSpace:  req.SpaceId,
		FromKey:        req.LinkedFrom,
	}
}

func pageGroup(types definitions, id string) *wiki.DirectoryGroup {
	group := &wiki.DirectoryGroup{SchemaId: id, SchemaKey: "sources", Title: "未分类"}
	if t := types[id]; t != nil {
		group.Title, group.SchemaKey = t.Title, t.SchemaKey
	}
	return group
}

// One ordered pass covers every type. SQL IN counts a page only once even
// if both inline text and a structured relationship refer to it.
func (work *Workspace) groupLinks(ctx context.Context, req *wiki.BrowseDirectoryRequest, types definitions, out *wiki.BrowseDirectoryResponse) error {
	byType := make(map[string]*wiki.DirectoryGroup)
	return readRows(work.store.Q(ctx).Listing(ctx, listingParams(req, ""))).each(readListings[queries.ListingRow](func(page *wiki.PageListing, _ []byte) {
		group := byType[page.SchemaId]
		if group == nil {
			group = pageGroup(types, page.SchemaId)
			byType[page.SchemaId] = group
			out.Groups = append(out.Groups, group)
		}
		group.Count++
		out.Total++
		if len(group.Recent) < 4 {
			group.Recent = append(group.Recent, page)
		}
	}))
}
