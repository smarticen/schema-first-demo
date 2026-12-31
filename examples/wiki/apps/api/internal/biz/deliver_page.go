package biz

import (
	"context"
	"encoding/json"
	"slices"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

// Internal compiler calls use the stored representation via work.pages.
// All public transports use the same transient, evidence-checked projection.
func (work *Workspace) AfterGetWikiPage(ctx context.Context, item *domain.WikiPage) error {
	if item == nil {
		return domain.ErrWikiPageNotFound
	}
	if err := work.check(ctx, item.SpaceId); err != nil {
		return err
	}
	changes, err := deliveryChanges(ctx, work.store, item.SpaceId)
	if err != nil {
		return err
	}
	if changes[item.PageKey].denied {
		return domain.ErrWikiPageNotFound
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

func (work *Workspace) readWikiPage(ctx context.Context, id uuid.UUID) (*domain.WikiPage, error) {
	var item *domain.WikiPage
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

func (work *Workspace) BeforeListWikiPages(ctx context.Context, opts *aipquery.ListOptions) (context.Context, error) {
	if opts == nil || opts.ScopeField != "space_id" || opts.ScopeValue == "" {
		return nil, domain.ErrWikiPageInvalidArgument
	}
	if err := work.check(ctx, opts.ScopeValue); err != nil {
		return nil, err
	}
	// Apply the visibility predicate before ordering and pagination.
	return domain.WithVisibleWikiPages(ctx, opts.ScopeValue), nil
}

func (work *Workspace) AfterListWikiPages(ctx context.Context, pages []*domain.WikiPage) error {
	if len(pages) == 0 {
		return nil
	}
	out, err := work.deliverPages(ctx, domain.VisibleWikiPages(ctx), pages)
	if err != nil {
		return err
	}
	copy(pages, out)
	return nil
}

func (work *Workspace) deliverPages(ctx context.Context, space string, pages []*domain.WikiPage) ([]*domain.WikiPage, error) {
	world, err := work.factWorld(ctx, space)
	if err != nil {
		return nil, err
	}
	changes, err := deliveryChanges(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	return lo.MapErr(pages, func(item *domain.WikiPage, _ int) (*domain.WikiPage, error) {
		if item.SpaceId != space || changes[item.PageKey].hidden {
			return nil, domain.ErrWikiPageNotFound
		}
		return world.deliver(item, changes)
	})
}

// Drop an entire joint group when any member is superseded. Keep a
// different group only if it already belonged to this frozen entry.
func (inv *inventory) stripExpired(e *entry) bool {
	if e == nil || len(e.Evidence) == 0 {
		return true
	}
	e.Facts = nil
	if inv.touched(e) {
		if !remainingSupport(e, inv.expired) {
			return true
		}
	} else {
		retainMedia(e)
	}
	return !retainScopes(e, inv.expired)
}

func retainMedia(e *entry) {
	e.MediaRefs = slices.DeleteFunc(e.MediaRefs, func(ref string) bool { return !slices.Contains(e.Evidence, mediaEvidence(ref)) })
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
	d := inv.currentOriginal(ref)
	return d == nil || d.staged
}

func (inv *inventory) touched(e *entry) bool {
	return slices.ContainsFunc(e.Evidence, inv.expired) || slices.ContainsFunc(e.Support, func(g *wiki.EvidenceGroup) bool {
		return g == nil || len(g.Required) == 0 || slices.ContainsFunc(g.Required, inv.expired)
	})
}

func (w *factWorld) deliver(item *domain.WikiPage, changes pageChanges) (*domain.WikiPage, error) {
	c, err := pageCandidate(item)
	if err != nil {
		return nil, err
	}
	return w.projectPage(c, changes)
}

// A legacy page may not yet have a structured projection.
func decodeProjection(raw []byte, out any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func pageCandidate(item *domain.WikiPage) (*candidate, error) {
	page := *item
	c := &candidate{page: &page}
	if err := decodeProjection(page.Entries, &c.entries); err != nil {
		return nil, err
	}
	if err := decodeProjection(page.AttributeFacts, &c.facts); err != nil {
		return nil, err
	}
	return c, nil
}

func (w *factWorld) projectPage(c *candidate, changes pageChanges) (*domain.WikiPage, error) {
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
	if c.stripFacts(w.inv.expired) {
		c.rebuildPendingFields()
	}
	w.pageFacts(c)
	c.render()
	return page, nil
}

// Both delivery and withdrawal remove individual expired field observations.
func (c *candidate) stripFacts(expired func(string) bool) bool {
	changed := false
	c.facts = slices.DeleteFunc(c.facts, func(f *wiki.AttributeFact) bool {
		if f == nil {
			return true
		}
		n := len(f.Evidence)
		f.Evidence = slices.DeleteFunc(f.Evidence, expired)
		changed = changed || n == 0 || n != len(f.Evidence)
		return len(f.Evidence) == 0
	})
	return changed
}

func (c *candidate) rebuildPendingFields() {
	c.page.Quality = "pending"
	new(publicationPlan).rebuildFields(c)
}
