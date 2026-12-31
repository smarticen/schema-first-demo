package biz

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/domain/contracts"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func contractTimestamp(t time.Time) *contracts.Timestamp {
	ts := timestamppb.New(t)
	return &contracts.Timestamp{Seconds: ts.Seconds, Nanos: ts.Nanos}
}
func (work *Workspace) ReadPublishedPage(ctx context.Context, req *wiki.ReadPublishedPageRequest) (*wiki.WikiPage, error) {
	var out *wiki.WikiPage
	err := work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		p := &publicationPlan{space: req.SpaceId, redirects: map[string]string{}}
		if err := p.loadRedirects(ctx, work); err != nil {
			return err
		}
		key := p.redirect(strings.TrimPrefix(req.PageKey, "/"))
		id, err := stringOr(domain.ErrWikiPageNotFound)(ops.SpaceID(req.SpaceId).ResolveKey(ctx, work.store.Q(ctx), key))
		if err != nil {
			return err
		}
		page, err := work.readWikiPage(ctx, uuidFrom(id))
		if err != nil {
			return err
		}
		out = &wiki.WikiPage{Id: id, SpaceId: page.SpaceId, TopicId: page.TopicId, PageKey: key, Title: page.Title, Summary: page.Summary, MarkdownBody: page.MarkdownBody,
			SourceRefs: page.SourceRefs, Attributes: page.Attributes, SchemaId: page.SchemaId, Archived: page.Archived, IdentityKey: page.IdentityKey,
			Status: int32(page.Status), Version: page.Version, Quality: page.Quality, Comparisons: page.Comparisons, CreatedAt: contractTimestamp(page.CreatedAt), UpdatedAt: contractTimestamp(page.UpdatedAt)}
		if len(page.AttributeFacts) > 0 {
			if err := json.Unmarshal(page.AttributeFacts, &out.AttributeFacts); err != nil {
				return err
			}
		}
		return json.Unmarshal(page.Entries, &out.Entries)
	})
	return out, err
}

func (work *Workspace) BrowseDirectory(ctx context.Context, req *wiki.BrowseDirectoryRequest) (*wiki.BrowseDirectoryResponse, error) {
	if req.Limit < 0 || req.Limit > 100 {
		return nil, domain.ErrWikiPageInvalidArgument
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
	return discardOnError(out, err)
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
		out.Total, err = queryCount(int64(out.Total)+int64(group.Count), nil)
		if err != nil {
			return err
		}
	}
	return work.frequentEntities(ctx, req.SpaceId, types, out)
}

// Count referring pages, not repeated mentions, self-links or a pair of
// inline + relation edges from the same page. No entity text goes through
// this aggregate while either endpoint is pending or no longer current.
func (work *Workspace) frequentEntities(ctx context.Context, space string, types definitions, out *wiki.BrowseDirectoryResponse) error {
	eligible := lo.FilterKeys(types, func(_ string, t *blueprint) bool { return t.Kind == "entity" })
	if len(eligible) == 0 {
		return nil
	}
	items, err := collect(readRows(ops.SpaceID(space).FrequentEntities(ctx, work.store.Q(ctx), definitionText(eligible))), ops.ProjectFrequentEntities)
	if err != nil {
		return err
	}
	out.FrequentEntities = append(out.FrequentEntities, items...)
	return nil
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
		page.UpdatedAt = contractTimestamp(t)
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
	limit := cmp.Or(int(req.Limit), 50)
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
		out.Total, err = queryCount(space.SchemaID(id).DirectoryCountType(ctx, q, archived))
		if err != nil {
			return err
		}
		window := space.SchemaID(id).Archived(archived).
			BeforeID(last).BeforeTime(stamp).Limit(int64(limit + 1))
		rows := readRows(window.DirectoryWindowType(ctx, q))
		return rows.each(readListings[queries.DirectoryWindowTypeRow](add))
	}
	out.Total, err = queryCount(space.DirectoryCount(ctx, q, archived))
	if err != nil {
		return err
	}
	window := space.BeforeID(last).Archived(archived).BeforeTime(stamp).Limit(int64(limit + 1))
	return readRows(window.DirectoryWindow(ctx, q)).each(readListings[queries.DirectoryWindowRow](add))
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
	var matched int64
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
		matched++
		if !started {
			started = page.Id == order.last
			return
		}
		appendListing(out, page, order.binding, order.limit)
	}
	q := work.store.Q(ctx)
	query := ops.SpaceID(req.SpaceId).SchemaID(order.id).Archived(storedFlag(req.Archived)).
		IncludeEntries(len(req.Filters) != 0).LinkedFrom(req.LinkedFrom).LinkedTo(req.LinkedTo)
	if topic, parseErr := uuid.Parse(req.Query); parseErr == nil && len(req.Query) == 36 {
		err = readRows(query.TopicID(topic.String()).DirectoryTopic(ctx, q)).each(readListings[queries.DirectoryTopicRow](accept))
	} else {
		err = readRows(query.Listing(ctx, q)).each(readListings[queries.ListingRow](accept))
	}
	if err == nil && !started {
		return invalid("目录已更新，请从第一页开始")
	}
	out.Total, err = queryCount(matched, err)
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
	filters := q.axisFilters(shape)
	if len(filters) == 0 && (shape.owner == nil || q.req.Filters[shape.owner.Key] == "") {
		return true
	}
	var entries []*entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e *entry) bool {
		return slices.ContainsFunc(e.Scopes, func(row *scope) bool {
			return row != nil && typedScope(shape, row) && q.subjectMatches(shape.owner, row.Subject) && filters.match(shape, row)
		})
	})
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
	return lo.Ternary[int64](value, 1, 0)
}
func groupCounts(rows []queries.GroupStatsRow, err error) (map[string]int32, error) {
	if err != nil {
		return nil, err
	}
	out := make(map[string]int32, len(rows))
	for _, row := range rows {
		if out[row.SchemaID], err = queryCount(row.Count, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}
