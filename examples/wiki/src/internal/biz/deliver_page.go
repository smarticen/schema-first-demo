package biz

import (
	"context"
	"encoding/json"
	"slices"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	"github.com/google/uuid"
)

// Internal compiler calls use the stored representation via work.pages.
// All public transports use the same transient, evidence-checked projection.
func (work *Workspace) AfterGetWikiPage(ctx context.Context, item *gen.WikiPage) error {
	if item == nil {
		return gen.ErrWikiPageNotFound
	}
	if err := work.check(ctx, item.SpaceId); err != nil {
		return err
	}
	changes, err := deliveryChanges(ctx, work.store, item.SpaceId)
	if err != nil {
		return err
	}
	if changes[item.PageKey].denied {
		return gen.ErrWikiPageNotFound
	}
	if changes[item.PageKey].hidden {
		*item = *pendingPage(item)
		return nil
	}
	c, err := pageCandidate(item)
	if err != nil {
		return err
	}
	w, err := work.pageWorld(ctx, c)
	if err != nil {
		return err
	}
	out, err := w.projectPage(c, changes)
	if err != nil {
		return err
	}
	*item = *out
	return nil
}

func (work *Workspace) readWikiPage(ctx context.Context, id uuid.UUID) (*gen.WikiPage, error) {
	var item *gen.WikiPage
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		item, err = work.pages.GetWikiPage(ctx, id)
		if err != nil {
			return err
		}
		return work.AfterGetWikiPage(ctx, item)
	})
	return item, err
}

func (work *Workspace) BeforeListWikiPages(ctx context.Context, opts *gen.ListOptions) (context.Context, error) {
	if opts == nil || opts.ScopeField != "space_id" || opts.ScopeValue == "" {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	if err := work.check(ctx, opts.ScopeValue); err != nil {
		return nil, err
	}
	// Apply the visibility predicate before ordering and pagination.
	return gen.WithVisibleWikiPages(ctx, opts.ScopeValue), nil
}

func (work *Workspace) AfterListWikiPages(ctx context.Context, pages []*gen.WikiPage) error {
	if len(pages) == 0 {
		return nil
	}
	out, err := work.deliverPages(ctx, gen.VisibleWikiPages(ctx), pages)
	if err != nil {
		return err
	}
	copy(pages, out)
	return nil
}

func (work *Workspace) deliverPages(ctx context.Context, space string, pages []*gen.WikiPage) ([]*gen.WikiPage, error) {
	world, err := work.factWorld(ctx, space)
	if err != nil {
		return nil, err
	}
	changes, err := deliveryChanges(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	out := make([]*gen.WikiPage, 0, len(pages))
	for _, item := range pages {
		if item.SpaceId != space || changes[item.PageKey].hidden {
			return nil, gen.ErrWikiPageNotFound
		}
		next, err := world.deliver(item, changes)
		if err != nil {
			return nil, err
		}
		out = append(out, next)
	}
	return out, nil
}

// Drop an entire joint group when any member is superseded. Keep a
// different group only if it already belonged to this frozen entry.
func (inv *inventory) stripExpired(e *entry) bool {
	if e == nil || len(e.Evidence) == 0 {
		return true
	}
	e.Facts = nil
	if inv.touched(e) && !remainingSupport(e, inv.expired) {
		return true
	}
	if !retainScopes(e, inv.expired) {
		return true
	}
	e.MediaRefs = slices.DeleteFunc(e.MediaRefs, func(ref string) bool { return !slices.Contains(e.Evidence, mediaEvidence(ref)) })
	return false
}

// A scoped claim must never become unconditional when its last scope expires.
func retainScopes(e *entry, expired func(string) bool) bool {
	if len(e.Scopes) == 0 {
		return true
	}
	e.Scopes = slices.DeleteFunc(e.Scopes, func(s *scope) bool {
		return s == nil || slices.ContainsFunc(s.ContextEvidence, expired)
	})
	return len(e.Scopes) > 0
}

func (inv *inventory) expired(ref string) bool {
	id, _, _ := splitRef(ref)
	return !inv.current([]string{ref}) || inv.docs[id].staged
}

func (inv *inventory) touched(e *entry) bool {
	return slices.ContainsFunc(e.Evidence, inv.expired) || slices.ContainsFunc(e.Support, func(g *wiki.EvidenceGroup) bool {
		return g == nil || len(g.Required) == 0 || slices.ContainsFunc(g.Required, inv.expired)
	})
}

func (w *factWorld) deliver(item *gen.WikiPage, changes pageChanges) (*gen.WikiPage, error) {
	c, err := pageCandidate(item)
	if err != nil {
		return nil, err
	}
	return w.projectPage(c, changes)
}

func pageCandidate(item *gen.WikiPage) (*candidate, error) {
	page := *item
	c := &candidate{page: &page}
	if len(page.Entries) > 0 {
		if err := json.Unmarshal(page.Entries, &c.entries); err != nil {
			return nil, err
		}
	}
	if len(page.AttributeFacts) > 0 {
		if err := json.Unmarshal(page.AttributeFacts, &c.facts); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (w *factWorld) projectPage(c *candidate, changes pageChanges) (*gen.WikiPage, error) {
	page := c.page
	c.schema = w.catalog.definitions[page.SchemaId]
	if len(c.entries) == 0 && page.TopicId == "" {
		// Unstructured legacy imports have no decision to decorate.
		if slices.ContainsFunc(page.SourceRefs, w.inv.expired) {
			page.MarkdownBody, page.Summary, page.SourceRefs, page.Quality = "", "", nil, "pending"
		}
		return page, nil
	}
	n := len(c.entries)
	removeAmbiguousMounts(c.entries)
	c.entries = slices.DeleteFunc(c.entries, w.inv.stripExpired)
	if n != len(c.entries) || len(page.SourceRefs) == 0 || slices.ContainsFunc(page.SourceRefs, w.inv.expired) {
		page.Quality = "pending"
	}
	if len(c.entries) == 0 {
		return pendingPage(page), nil
	}
	changes.cleanPage(c)
	w.currentAttributes(c)
	display := &wiki.WikiPage{SpaceId: page.SpaceId, TopicId: page.TopicId, Archived: page.Archived, Entries: c.entries}
	if err := w.pageFacts(display); err != nil {
		return nil, err
	}
	c.render()
	return page, nil
}

func (w *factWorld) currentAttributes(c *candidate) {
	expired := false
	c.facts = slices.DeleteFunc(c.facts, func(f *wiki.AttributeFact) bool {
		if f == nil {
			return true
		}
		if len(f.Evidence) > 0 && !slices.ContainsFunc(f.Evidence, w.inv.expired) {
			return false
		}
		expired = true
		f.Evidence = slices.DeleteFunc(f.Evidence, w.inv.expired)
		return len(f.Evidence) == 0
	})
	if !expired {
		return
	}
	c.rebuildPendingFields()
}

func (c *candidate) rebuildPendingFields() {
	c.page.Quality = "pending"
	projection := &withdrawal{publicationPlan: &publicationPlan{}}
	projection.rebuildFields(c)
}
