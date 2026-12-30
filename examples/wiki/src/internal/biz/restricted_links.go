package biz

import (
	"context"
	"encoding/json"
	"strings"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

// Only sources of incoming links to an unavailable target need changes.
// A directory summary has already discarded the link markup. Rebuild it
// from the original first line when the default label could reveal a key.
type restrictedLinks map[string]restrictedPage
type restrictedPage struct {
	targets pageChanges
	summary string
}

func loadRestrictedLinks(ctx context.Context, db gen.Statements, space string, summaries bool, keys []string) (restrictedLinks, error) {
	if keys != nil && len(keys) == 0 {
		return nil, nil
	}
	links := restrictedLinks{}
	err := readRows(db.Q(ctx).RestrictedLinks(ctx, queries.RestrictedLinksParams{
		SpaceID:          space,
		AllPages:         keys == nil,
		PageKeys:         string(definitionJSON(keys)),
		IncludeSummaries: summaries,
		StatementFence:   statementFence,
	})).each(func(record queries.RestrictedLinksRow) error {
		var key, raw, body string
		key, raw, body = record.FromKey, record.Targets, record.Excerpt
		var keys []string
		if err := json.Unmarshal([]byte(raw), &keys); err != nil {
			return err
		}
		page := restrictedPage{targets: pageChanges{}}
		for _, key := range keys {
			page.targets[key] = pageChange{hidden: true}
		}
		if clean := page.targets.scrubLinks(body); clean != body {
			page.summary = firstLine(internalLink.ReplaceAllString(clean, "$2"))
		}
		links[key] = page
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

func listedKeys(out *wiki.BrowseDirectoryResponse) []string {
	keys := make([]string, 0, len(out.Items))
	for _, page := range out.Items {
		keys = append(keys, page.PageKey)
	}
	for _, group := range out.Groups {
		for _, page := range group.Recent {
			keys = append(keys, page.PageKey)
		}
	}
	return keys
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
	for _, page := range out.Items {
		links.cleanListing(page, types)
	}
	for _, group := range out.Groups {
		for _, page := range group.Recent {
			links.cleanListing(page, types)
		}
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
	p, ok := q.restricted[r.subject]
	if !ok {
		return
	}
	p.cleanValues(q.typed[r.schema], fields)
	if clean := p.targets.scrubLinks(unit.Entry.Text); clean != unit.Entry.Text {
		unit.Entry.Text = clean
		q.scoreVisibleText(r.id, unit.Title, clean)
		q.get(r.id).unlinked = true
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
