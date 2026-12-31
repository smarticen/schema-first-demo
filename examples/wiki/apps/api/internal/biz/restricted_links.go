package biz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
)

// Only sources of incoming links to an unavailable target need changes.
// A directory summary has already discarded the link markup. Rebuild it
// from the original first line when the default label could reveal a key.
type restrictedLinks map[string]restrictedPage
type restrictedPage struct {
	targets pageChanges
	summary string
}

func loadRestrictedLinks(ctx context.Context, db domain.Statements, space string, summaries bool, keys []string) (restrictedLinks, error) {
	if keys != nil && len(keys) == 0 {
		return nil, nil
	}
	links := restrictedLinks{}
	query := ops.SpaceID(space).PageKeys(definitionText(keys)).AllPages(keys == nil).
		IncludeSummaries(summaries).StatementFence(statementFence)
	err := readRows(query.RestrictedLinks(ctx, db.Q(ctx))).each(func(record queries.RestrictedLinksRow) error {
		var keys []string
		if err := json.Unmarshal([]byte(record.Targets), &keys); err != nil {
			return err
		}
		page := restrictedPage{targets: lo.SliceToMap(keys, func(key string) (string, pageChange) {
			return key, pageChange{hidden: true}
		})}
		if clean := page.targets.scrubLinks(record.Excerpt); clean != record.Excerpt {
			page.summary = firstLine(internalLink.ReplaceAllString(clean, "$2"))
		}
		links[record.FromKey] = page
		return nil
	})
	return links, err
}

func (p restrictedPage) cleanValues(t *blueprint, values map[string]string) {
	for key, v := range values {
		f := &wiki.AttributeFact{Key: key, Value: v}
		if p.targets.pruneAttribute(t, f) {
			if f.Value == "" {
				delete(values, key)
			} else {
				values[key] = f.Value
			}
		}
	}
}

func (links restrictedLinks) cleanListing(page *wiki.PageListing, types definitions) {
	if p, ok := links[page.PageKey]; ok {
		if p.summary != "" && page.Quality != "pending" {
			page.Summary = p.summary
		}
		p.cleanValues(types[page.SchemaId], page.Attributes)
	}
}

func directoryListings(out *wiki.BrowseDirectoryResponse) []*wiki.PageListing {
	pages := slices.Clip(out.Items)
	for _, group := range out.Groups {
		pages = append(pages, group.Recent...)
	}
	return pages
}

func listedKeys(out *wiki.BrowseDirectoryResponse) []string {
	return lo.Map(directoryListings(out), func(page *wiki.PageListing, _ int) string { return page.PageKey })
}

// Filtering must see exactly the text and attributes that a reader
// can inspect. Ordinary windows need this only for the returned rows.
func (work *Workspace) restrictionsForFilter(ctx context.Context, req *wiki.BrowseDirectoryRequest) (restrictedLinks, error) {
	if req.Query == "" && len(req.Filters) == 0 {
		return nil, nil
	}
	return loadRestrictedLinks(ctx, work.store, req.SpaceId, req.Query != "", nil)
}

func (links restrictedLinks) cleanDirectory(out *wiki.BrowseDirectoryResponse, types definitions) {
	if len(links) == 0 {
		return
	}
	for _, page := range directoryListings(out) {
		links.cleanListing(page, types)
	}
}

func (q *searchSet) unavailableLinks(ctx context.Context) error {
	if len(q.unavailable) == 0 {
		return nil
	}
	links, err := loadRestrictedLinks(ctx, q.db, q.req.SpaceId, false, nil)
	q.restricted = links
	return err
}

func (q *searchSet) stripInaccessibleLinks(r indexRow, unit fragment, fields map[string]string) {
	p, ok := q.restricted[r.Subject]
	if !ok {
		return
	}
	p.cleanValues(q.typed[r.SchemaID], fields)
	if clean := p.targets.scrubLinks(unit.Entry.Text); clean != unit.Entry.Text {
		unit.Entry.Text = clean
		q.scoreVisibleText(r.ID, unit.Title, clean)
		q.get(r.ID).unlinked = true
	}
}

func (q *searchSet) scoreVisibleText(id int64, title, body string) {
	signal := q.get(id)
	*signal = signals{}
	delete(q.mountScores, id)
	if strings.TrimSpace(q.req.Query) == "" {
		return
	}
	words := rankTerms(q.req.Query)
	a, b := terms(title, false), terms(body, false)
	if words.count(a)+words.count(b) > 0 {
		signal.text = words.rank(a, b)
	}
}
