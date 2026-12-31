package biz

import (
	"cmp"
	"context"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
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
	return readRows(ops.SpaceID(space).DirectoryPageKeys(ctx, work.store.Q(ctx), definitionText(keys))).each(readListings[queries.DirectoryPageKeysRow](accept))
}

func (work *Workspace) keyWindow(ctx context.Context, req *wiki.BrowseDirectoryRequest, out *wiki.BrowseDirectoryResponse) error {
	if !exclusiveWindow(req) || len(req.PageKeys) > 100 || req.GroupLinks || linkTarget(req) != "" {
		return domain.ErrWikiPageInvalidArgument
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
		return true, domain.ErrWikiPageInvalidArgument
	}
	if linkTarget(req) == "" {
		return false, nil
	}
	if req.Archived || (req.LinkedTo != "" && req.LinkedFrom != "") {
		return true, domain.ErrWikiPageInvalidArgument
	}
	visible := false
	err := work.exactPages(ctx, req.SpaceId, []string{linkTarget(req)}, func(_ *wiki.PageListing, _ []byte) {
		visible = true
	})
	return !visible, err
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
	query := ops.SpaceID(req.SpaceId).SchemaID("").Archived(0).IncludeEntries(false).
		LinkedFrom(req.LinkedFrom).LinkedTo(req.LinkedTo)
	rows := readRows(query.Listing(ctx, work.store.Q(ctx)))
	total, err := queryCount(int64(len(rows.items)), rows.err)
	if err != nil {
		return err
	}
	out.Total = total
	return rows.each(readListings[queries.ListingRow](func(page *wiki.PageListing, _ []byte) {
		group := byType[page.SchemaId]
		if group == nil {
			group = pageGroup(types, page.SchemaId)
			byType[page.SchemaId] = group
			out.Groups = append(out.Groups, group)
		}
		group.Count++
		if len(group.Recent) < 4 {
			group.Recent = append(group.Recent, page)
		}
	}))
}
