package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func pageTime(t time.Time) *wiki.Timestamp {
	v := timestamppb.New(t)
	return &wiki.Timestamp{Seconds: v.Seconds, Nanos: v.Nanos}
}
func (work *Workspace) ReadPublishedPage(ctx context.Context, req *wiki.ReadPublishedPageRequest) (*wiki.WikiPage, error) {
	var out *wiki.WikiPage
	err := work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		p := &publicationPlan{space: req.SpaceId, redirects: map[string]string{}}
		if err := p.loadRedirects(ctx, work); err != nil {
			return err
		}
		key := p.redirect(strings.TrimPrefix(req.PageKey, "/"))
		id, err := stringOr(gen.ErrWikiPageNotFound)(ops.SpaceID(req.SpaceId).ResolveKey(ctx, work.store.Q(ctx), key))
		if err != nil {
			return err
		}
		page, err := work.readWikiPage(ctx, uuidFrom(id))
		if err != nil {
			return err
		}
		out = &wiki.WikiPage{Id: id, SpaceId: page.SpaceId, TopicId: page.TopicId, PageKey: key, Title: page.Title, Summary: page.Summary, MarkdownBody: page.MarkdownBody,
			SourceRefs: page.SourceRefs, Attributes: page.Attributes, SchemaId: page.SchemaId, Archived: page.Archived, IdentityKey: page.IdentityKey,
			Status: int32(page.Status), Version: page.Version, Quality: page.Quality, Comparisons: page.Comparisons, CreatedAt: pageTime(page.CreatedAt), UpdatedAt: pageTime(page.UpdatedAt)}
		if len(page.AttributeFacts) > 0 {
			if err := json.Unmarshal(page.AttributeFacts, &out.AttributeFacts); err != nil {
				return err
			}
		}
		if err := json.Unmarshal(page.Entries, &out.Entries); err != nil {
			return err
		}
		return nil
	})
	return out, err
}

func (work *Workspace) BrowseDirectory(ctx context.Context, req *wiki.BrowseDirectoryRequest) (*wiki.BrowseDirectoryResponse, error) {
	if req.Limit < 0 || req.Limit > 100 {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	out := &wiki.BrowseDirectoryResponse{}
	err := work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		types, err := publishedDefinitions(ctx, work.store, req.SpaceId)
		if err != nil {
			return err
		}
		links, err := work.restrictionsForFilter(ctx, req)
		if err != nil {
			return err
		}
		if err = work.loadDirectory(ctx, req, types, out, links); err != nil {
			return err
		}
		if req.Query == "" {
			links, err = loadRestrictedLinks(ctx, work.store, req.SpaceId, true, listedKeys(out))
			if err != nil {
				return err
			}
		}
		links.cleanDirectory(out, types)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (work *Workspace) loadDirectory(ctx context.Context, req *wiki.BrowseDirectoryRequest, types definitions, out *wiki.BrowseDirectoryResponse, links restrictedLinks) error {
	handled, err := work.directoryLinkMode(ctx, req, out)
	if handled || err != nil {
		return err
	}
	if req.GroupLinks {
		return work.groupLinks(ctx, req, types, out)
	}
	if overviewRequest(req) {
		return work.groups(ctx, req, types, out)
	}
	return work.listing(ctx, req, types, out, links)
}

func (work *Workspace) groups(ctx context.Context, req *wiki.BrowseDirectoryRequest, types definitions, out *wiki.BrowseDirectoryResponse) error {
	counts, err := groupCounts(ops.SpaceID(req.SpaceId).GroupStats(ctx, work.store.Q(ctx), 0))
	if err != nil {
		return err
	}
	for id := range types {
		if _, ok := counts[id]; !ok {
			counts[id] = 0
		}
	}
	for _, id := range slices.Sorted(maps.Keys(counts)) {
		group := pageGroup(types, id)
		group.Count = counts[id]
		if req.IncludeRecent {
			if err = readRows(ops.SpaceID(req.SpaceId).SchemaID(id).GroupRecent(ctx, work.store.Q(ctx), 0)).each(readListings[queries.GroupRecentRow](func(page *wiki.PageListing, _ []byte) {
				group.Recent = append(group.Recent, page)
			})); err != nil {
				return err
			}
		}
		out.Groups = append(out.Groups, group)
		out.Total += group.Count
	}
	return work.frequentEntities(ctx, req.SpaceId, types, out)
}

// Count referring pages, not repeated mentions, self-links or a pair of
// inline + relation edges from the same page. No entity text goes through
// this aggregate while either endpoint is pending or no longer current.
func (work *Workspace) frequentEntities(ctx context.Context, space string, types definitions, out *wiki.BrowseDirectoryResponse) error {
	var eligible []string
	for id, t := range types {
		if t.Kind == "entity" {
			eligible = append(eligible, id)
		}
	}
	if len(eligible) == 0 {
		return nil
	}
	return readRows(ops.SpaceID(space).FrequentEntities(ctx, work.store.Q(ctx), string(definitionJSON(eligible)))).each(func(record queries.FrequentEntitiesRow) error {
		var item wiki.FrequentEntity
		item.TopicId = record.TopicID
		item.Title = record.Title
		item.ReferringPages = int32(record.N)
		item.PageKey = record.PageKey
		out.FrequentEntities = append(out.FrequentEntities, &item)
		return nil
	})
}

func readListings[T queries.ListingRow | queries.GroupRecentRow | queries.DirectorySelectionRow | queries.DirectoryPageKeysRow | queries.DirectoryTopicRow | queries.DirectoryWindowRow | queries.DirectoryWindowTypeRow](accept func(*wiki.PageListing, []byte)) func(T) error {
	return func(record T) error {
		row := queries.ListingRow(record)
		page := wiki.PageListing{Id: row.ID, PageKey: row.PageKey, SchemaId: row.SchemaID, Title: row.Title, Summary: row.Summary, Quality: row.Quality, Archived: row.Archived != 0, TopicId: row.TopicID}
		stamp := row.UpdatedAt
		entries := []byte(row.Entries)
		if err := json.Unmarshal([]byte(row.Attributes), &page.Attributes); err != nil {
			return err
		}
		t, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return err
		}
		// A pending summary and its fields may quote superseded material.
		// The full read computes the surviving observations individually.
		if page.Quality == "pending" {
			page.Summary = ""
			page.Attributes = nil
			entries = nil
		}
		page.UpdatedAt = pageTime(t)
		accept(&page, entries)
		return nil
	}
}
func (types definitions) typeID(key string) string {
	if key == "sources" {
		return ""
	}
	for _, t := range types {
		if t.SchemaKey == key {
			return t.Id
		}
	}
	return key
}

func (work *Workspace) listing(ctx context.Context, req *wiki.BrowseDirectoryRequest, types definitions, out *wiki.BrowseDirectoryResponse, links restrictedLinks) error {
	limit := int(req.Limit)
	if limit == 0 {
		limit = 50
	}
	id := types.typeID(req.NodeType)
	if id == "*" {
		id = ""
	}
	binding, err := work.directoryBinding(ctx, req)
	if err != nil {
		return err
	}
	last, err := cursorPage(req.Cursor, binding)
	if err != nil {
		return err
	}
	if req.Query == "" && len(req.Filters) == 0 && linkTarget(req) == "" {
		return work.directoryWindow(ctx, req, out, id, last, binding, limit)
	}
	order := directoryOrder{id, last, binding, limit}
	if used, err := work.facetWindow(ctx, req, types[id], out, order); used || err != nil {
		return err
	}
	return work.filteredListing(ctx, req, types, out, order, links)
}

type directoryOrder struct {
	id, last, binding string
	limit             int
}

// In SQLite BLOBs sort after every TEXT value. A NULL first boundary
// therefore starts before the newest timestamp without a fake date.
func (work *Workspace) directoryWindow(ctx context.Context, req *wiki.BrowseDirectoryRequest, out *wiki.BrowseDirectoryResponse, id, last, binding string, limit int) error {
	stamp, err := work.directoryBoundary(ctx, req, last)
	if err != nil {
		return err
	}
	q := work.store.Q(ctx)
	add := func(page *wiki.PageListing, _ []byte) { appendListing(out, page, binding, limit) }
	archived := storedFlag(req.Archived)
	space := ops.SpaceID(req.SpaceId)
	if id != "" || req.NodeType == "sources" {
		n, err := space.SchemaID(id).DirectoryCountType(ctx, q, archived)
		if err != nil {
			return err
		}
		out.Total = int32(n)
		return readRows(q.DirectoryWindowType(ctx, queries.DirectoryWindowTypeParams{
			SpaceID:    req.SpaceId,
			Archived:   archived,
			SchemaID:   id,
			BeforeTime: stamp,
			BeforeID:   last,
			Limit:      int64(limit + 1),
		})).each(readListings[queries.DirectoryWindowTypeRow](add))
	}
	n, err := space.DirectoryCount(ctx, q, archived)
	if err != nil {
		return err
	}
	out.Total = int32(n)
	return readRows(q.DirectoryWindow(ctx, queries.DirectoryWindowParams{
		SpaceID:    req.SpaceId,
		Archived:   archived,
		BeforeTime: stamp,
		BeforeID:   last,
		Limit:      int64(limit + 1),
	})).each(readListings[queries.DirectoryWindowRow](add))
}

func appendListing(out *wiki.BrowseDirectoryResponse, page *wiki.PageListing, binding string, limit int) {
	if len(out.Items) < limit {
		out.Items = append(out.Items, page)
		return
	}
	if out.NextCursor == "" {
		boundary := out.Items[limit-1].Id
		out.NextCursor = boundary + "." + pageCursorTag(boundary, binding)
	}
}

func (work *Workspace) filteredListing(ctx context.Context, req *wiki.BrowseDirectoryRequest, types definitions, out *wiki.BrowseDirectoryResponse, order directoryOrder, links restrictedLinks) error {
	started := order.last == ""
	filter, err := newSearch(work.store, &retrieve.SearchKnowledgeRequest{SpaceId: req.SpaceId, Filters: req.Filters})
	if err != nil {
		return err
	}
	if len(req.Filters) > 0 {
		if err = filter.metadata(ctx); err != nil {
			return err
		}
	}
	accept := func(page *wiki.PageListing, entries []byte) {
		links.cleanListing(page, types)
		if !filter.matchesListing(req, types, page, entries) {
			return
		}
		out.Total++
		if !started {
			started = page.Id == order.last
			return
		}
		appendListing(out, page, order.binding, order.limit)
	}
	q := work.store.Q(ctx)
	params := listingParams(req, order.id)
	if topic, parseErr := uuid.Parse(req.Query); parseErr == nil && len(req.Query) == 36 {
		err = readRows(q.DirectoryTopic(ctx, queries.DirectoryTopicParams{
			IncludeEntries: params.IncludeEntries,
			SpaceID:        req.SpaceId,
			Archived:       params.Archived,
			TopicID:        topic.String(),
			FilterSchema:   order.id,
			SchemaID:       order.id,
			LinkedTo:       req.LinkedTo,
			BacklinkSpace:  req.SpaceId,
			ToKey:          req.LinkedTo,
			LinkedFrom:     req.LinkedFrom,
			OutboundSpace:  req.SpaceId,
			FromKey:        req.LinkedFrom,
		})).each(readListings[queries.DirectoryTopicRow](accept))
	} else {
		err = readRows(q.Listing(ctx, params)).each(readListings[queries.ListingRow](accept))
	}
	if err == nil && !started {
		return invalid("目录已更新，请从第一页开始")
	}
	return err
}

func (q *searchSet) matchesListing(req *wiki.BrowseDirectoryRequest, types definitions, page *wiki.PageListing, entries []byte) bool {
	if req.NodeType == "sources" && page.SchemaId != "" {
		return false
	}
	if id, err := uuid.Parse(req.Query); err == nil && len(req.Query) == 36 {
		return id.String() == page.TopicId && q.lists(types[page.SchemaId], page, entries)
	}
	if !strings.Contains(normalized(page.Title+"\n"+page.Summary), normalized(req.Query)) {
		return false
	}
	return q.lists(types[page.SchemaId], page, entries)
}

// Facets of one page are unions for display only. Two selected filters
// must match the very same evidence tuple, including its subject.
func (q *searchSet) lists(t *blueprint, page *wiki.PageListing, raw []byte) bool {
	if len(q.req.Filters) == 0 {
		return true
	}
	if !q.accepts(t, page.SchemaId, page.Attributes) {
		return false
	}
	shape := dimensions(t)
	if !shape.isFiltered(q.req.Filters) {
		return true
	}
	var entries []*entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return false
	}
	for _, e := range entries {
		for _, row := range e.Scopes {
			if row != nil && typedScope(shape, row) && q.subjectMatches(shape.owner, row.Subject) && q.matchesFilters(shape, row) {
				return true
			}
		}
	}
	return false
}
func (shape scopeShape) isFiltered(filters map[string]string) bool {
	if shape.owner != nil && filters[shape.owner.Key] != "" {
		return true
	}
	for key := range shape.axes {
		if filters[key] != "" {
			return true
		}
	}
	return false
}

func filtersMatch(schema *blueprint, attrs, filters map[string]string) bool {
	for key, wanted := range filters {
		f := propertyByKey(schema, key)
		if f == nil || attrs[key] == "" {
			return false
		}
		if !attributeMatches(attrs[key], wanted) {
			return false
		}
	}
	return true
}

func (work *Workspace) directoryBoundary(ctx context.Context, req *wiki.BrowseDirectoryRequest, last string) (sql.NullString, error) {
	if last == "" {
		return sql.NullString{}, nil
	}
	date, err := ops.SpaceID(req.SpaceId).ID(last).DirectoryBoundary(ctx, work.store.Q(ctx), storedFlag(req.Archived))
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, invalid("目录已更新，请从第一页开始")
	}
	return sql.NullString{String: date, Valid: err == nil}, err
}

func storedFlag(value bool) int64 {
	if value {
		return 1
	}
	return 0
}
func groupCounts(rows []queries.GroupStatsRow, err error) (map[string]int32, error) {
	out := make(map[string]int32, len(rows))
	for _, row := range rows {
		out[row.SchemaID] = int32(row.Count)
	}
	return out, err
}
