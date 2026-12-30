package biz

import (
	"context"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

// Identity survives a normal edit. A link known before publication can
// report the pending state, but never an earlier title, field or excerpt.
func pendingPage(page *gen.WikiPage) *gen.WikiPage {
	return &gen.WikiPage{
		ID: page.ID, SpaceId: page.SpaceId, SchemaId: page.SchemaId, TopicId: page.TopicId, PageKey: page.PageKey,
		Status: page.Status, Version: page.Version, Archived: page.Archived, CreatedAt: page.CreatedAt, UpdatedAt: page.UpdatedAt,
		Title: "原件待更新", Quality: "pending", Entries: definitionJSON([]*entry{}), AttributeFacts: definitionJSON([]*wiki.AttributeFact{}),
	}
}

type pageChange struct{ hidden, denied bool }
type pageChanges map[string]pageChange

func deliveryChanges(ctx context.Context, db gen.Statements, space string) (pageChanges, error) {
	changes := pageChanges{}
	err := readRows(db.Q(ctx).DeliveryChanges(ctx, space)).each(func(record queries.DeliveryChangesRow) error {
		var key string
		var hidden, denied bool
		key, hidden, denied = record.PageKey, record.Suspended, record.Affected
		changes[key] = pageChange{hidden, hidden && denied}
		return nil
	})
	return changes, err
}

func (changes pageChanges) scrubLinks(text string) string {
	if len(changes) == 0 || !strings.Contains(text, "[[") || isDeclaration(text) {
		return text
	}
	return internalLink.ReplaceAllStringFunc(text, func(link string) string {
		parts := internalLink.FindStringSubmatch(link)
		key, _, _ := strings.Cut(parts[1], "#")
		if changes[strings.TrimSpace(key)].hidden {
			// An explicit label belongs to the independent source. The
			// generated fallback label would expose the target's address.
			if label := strings.TrimSpace(parts[2]); label != "" && label != strings.TrimSpace(key) {
				return parts[2]
			}
			return "关联页面暂不可读"
		}
		return link
	})
}

func (changes pageChanges) cleanPage(c *candidate) {
	if len(changes) == 0 {
		return
	}
	if _, ok := changes[c.page.PageKey]; ok {
		c.page.Title, c.page.IdentityKey, c.page.Quality = "部分原件待更新", "", "pending"
	}
	for _, e := range c.entries {
		e.Title = changes.scrubLinks(e.Title)
		e.Text = changes.scrubLinks(e.Text)
		for _, g := range e.Support {
			if g != nil {
				g.Excerpt = changes.scrubLinks(g.Excerpt)
			}
		}
	}
	edited := false
	for _, fact := range c.facts {
		if fact != nil && changes.pruneAttribute(c.schema, fact) {
			edited = true
		}
	}
	if edited {
		c.facts = slices.DeleteFunc(c.facts, func(f *wiki.AttributeFact) bool { return f == nil || f.Value == "" })
		c.rebuildPendingFields()
	}
}

func (changes pageChanges) pruneAttribute(t *blueprint, f *wiki.AttributeFact) bool {
	field := propertyByKey(t, f.Key)
	if field == nil {
		return false
	}
	rows := valueRows(f.Value)
	old := len(rows)
	rows = slices.DeleteFunc(rows, func(row attributeChoice) bool {
		return changes[row.Owner].hidden || (propertyControl(field) == "relation" && changes[row.Value].hidden)
	})
	if len(rows) == old {
		return false
	}
	f.Value = packRows(rows)
	return true
}
