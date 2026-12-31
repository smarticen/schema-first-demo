package biz

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
)

func (work *Workspace) commit(ctx context.Context, run *Run, p *publicationPlan) error {
	if err := p.persistTopics(ctx, work.store); err != nil {
		return err
	}
	if err := ops.SpaceID(p.space).PublishFacts(ctx, work.store.Q(ctx), definitionText(p.ledger)); err != nil {
		return err
	}
	if err := p.clearObsoleteRoutes(ctx, work.store); err != nil {
		return err
	}
	if err := work.retirePages(ctx, run, p); err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(p.current)) {
		if err := work.publishPage(ctx, run, p.current[key]); err != nil {
			return err
		}
	}
	for from, to := range p.redirects {
		if err := ops.SpaceID(p.space).OldKey(from).Redirect(ctx, work.store.Q(ctx), to); err != nil {
			return err
		}
	}
	if err := work.store.Q(ctx).ClearIssues(ctx, p.space); err != nil {
		return err
	}
	if err := p.writeIssues(ctx, work.store, ""); err != nil {
		return err
	}
	return work.publishDefinitions(ctx, p)
}
func (work *Workspace) publishDefinitions(ctx context.Context, p *publicationPlan) error {
	// Preserve edits saved while this plan was compiling. The frozen definition
	// becomes visible. The current target is compared with it on the next run.
	if len(p.strategies) == 0 {
		return nil
	}
	if err := p.schema.persist(ctx, work.store, p.space); err != nil {
		return err
	}
	if err := work.store.Q(ctx).ClearDefinitions(ctx, p.space); err != nil {
		return err
	}
	for id, t := range p.schema.queued {
		if err := ops.SpaceID(p.space).SchemaID(id).PublishFrozen(ctx, work.store.Q(ctx), definitionText(t)); err != nil {
			return err
		}
	}
	return nil
}

func (work *Workspace) retirePages(ctx context.Context, run *Run, p *publicationPlan) error {
	for _, key := range slices.Sorted(maps.Keys(p.old)) {
		old := p.old[key]
		if p.current[key] != nil {
			continue
		}
		if err := work.removeProjection(ctx, old); err != nil {
			return err
		}
		if err := work.logChange(ctx, old, run.ID, "", "retract", "页面退役或证据撤回"); err != nil {
			return err
		}
		// Reserve even a retired key without a successor.
		if !lo.HasKey(p.redirects, key) {
			p.redirects[key] = ""
		}
		run.recordPageChange(old, nil)
	}
	return nil
}

func clearPageIndex(ctx context.Context, q queries.Querier, page *domain.WikiPage) error {
	space := ops.SpaceID(page.SpaceId)
	if err := space.ClearEvidence(ctx, q, page.PageKey); err != nil {
		return err
	}
	if err := space.ClearLinks(ctx, q, page.PageKey); err != nil {
		return err
	}
	return space.ClearWikiSearch(ctx, q, page.PageKey)
}

func (work *Workspace) removeProjection(ctx context.Context, page *domain.WikiPage) error {
	q := work.store.Q(ctx)
	if err := clearPageIndex(ctx, q, page); err != nil {
		return err
	}
	if err := q.RetireRoutes(ctx, page.ID.String()); err != nil {
		return err
	}
	if err := q.ClearRetiredPointers(ctx, page.ID.String()); err != nil {
		return err
	}
	if err := ops.SpaceID(page.SpaceId).RemoveReviews(ctx, q, page.PageKey); err != nil {
		return err
	}
	return work.pages.DeleteWikiPage(ctx, page.ID)
}

// A withdrawal replaces issues only on the affected page. A publication
// replaces all issues, including those without an assigned page.
func (p *publicationPlan) writeIssues(ctx context.Context, db domain.Statements, pageKey string) error {
	for _, issue := range p.issues {
		if pageKey != "" && issue.PageKey != pageKey {
			continue
		}
		if err := storeIssue(ctx, db, p.space, issue); err != nil {
			return err
		}
	}
	return nil
}

func storeIssue(ctx context.Context, db domain.Statements, space string, issue *meta.GovernanceIssue) error {
	return ops.SpaceID(space).PageKey(issue.PageKey).
		Detail(issue.Detail).Evidence(definitionText(issue.Evidence)).
		Kind(issue.Kind).SchemaID(issue.SchemaId).SourceID(issue.SourceId).
		AddIssue(ctx, db.Q(ctx))
}

// Routing selects a canonical identity before this decision. An event is an
// identity, not a cursor: correcting a record updates its page just like an entity.
func createPageVersion(pageID string) bool { return pageID == "" }

func (work *Workspace) publishPage(ctx context.Context, run *Run, c *candidate) error {
	page := c.previous
	if !matchesPage(c.previous, c.page) {
		var id string
		if page != nil {
			id = page.ID.String()
		}
		var err error
		if createPageVersion(id) {
			page, err = work.pages.CreateWikiPage(ctx, c.page)
		} else {
			c.page.ID, c.page.Version = page.ID, page.Version
			page, err = work.pages.UpdateWikiPage(ctx, c.page)
		}
		if err != nil {
			return err
		}
		if err = indexPage(ctx, work.store, page, c.entries, c.schema); err != nil {
			return err
		}
		if err = work.logChanges(ctx, run.ID, c); err != nil {
			return err
		}
		run.recordPageChange(c.previous, page)
	}
	pub := Publication{ID: page.ID.String(), Version: page.Version, Schema: page.SchemaId, SchemaVersion: lo.FromPtr(c.schema).Version}
	for _, doc := range c.documents {
		pub.Cursor = doc.snap.Cursor
		if pub != doc.previous {
			if err := work.publishPointer(ctx, doc.snap, pub); err != nil {
				return err
			}
		}
	}
	return nil
}

// Count a retraction when a current page leaves the published directory.
// Editing or deleting an already historical copy cannot retract it twice.
func (run *Run) recordPageChange(before, after *domain.WikiPage) {
	run.Changed++
	if before != nil && !before.Archived && (after == nil || after.Archived) {
		run.Withdrawn++
	}
}

func indexPage(ctx context.Context, db domain.Statements, page *domain.WikiPage, entries []*entry, t *blueprint) error {
	if err := clearPageIndex(ctx, db.Q(ctx), page); err != nil {
		return err
	}
	if page.Archived {
		return nil
	}
	target := indexTarget{page.SpaceId, "wiki", page.PageKey, "", page.Title}
	for _, e := range entries {
		indexed := *e
		indexed.Text = quotedText(e)
		if err := target.add(ctx, db, &indexed, nil); err != nil {
			return err
		}
		for _, ref := range e.Evidence {
			id, version, anchor := splitRef(ref)
			if err := ops.SpaceID(page.SpaceId).PageKey(page.PageKey).
				Anchor(anchor).Cursor(version).EntryID(e.Id).SourceID(id).
				NewEvidence(ctx, db.Q(ctx)); err != nil {
				return err
			}
		}
	}
	for _, link := range pageEdges(page, t) {
		if err := ops.SpaceID(page.SpaceId).FromKey(link.From).Kind(link.Kind).ToKey(link.To).NewLink(ctx, db.Q(ctx)); err != nil {
			return err
		}
	}
	return nil
}

func pageEdges(page *domain.WikiPage, t *blueprint) []Edge {
	var edges []Edge
	for _, parts := range internalLink.FindAllStringSubmatch(page.MarkdownBody, -1) {
		key, _, _ := strings.Cut(parts[1], "#")
		edges = append(edges, Edge{page.PageKey, key, "inline"})
	}
	for _, f := range lo.FromPtr(t).Properties {
		if propertyControl(f) != "relation" {
			continue
		}
		for _, ref := range choices(page.Attributes[f.Key]) {
			edges = append(edges, Edge{page.PageKey, ref, "relation"})
		}
	}
	return edges
}

func (work *Workspace) logChange(ctx context.Context, page *domain.WikiPage, run, id, operation, reason string) error {
	return ops.SpaceID(page.SpaceId).PageKey(page.PageKey).
		EntryID(id).Operation(operation).Reason(reason).RunID(run).
		AddChange(ctx, work.store.Q(ctx))
}

func (work *Workspace) logChanges(ctx context.Context, run string, c *candidate) error {
	write := func(id, op, reason string) error {
		return work.logChange(ctx, c.page, run, id, op, reason)
	}
	if c.previous != nil && !c.previous.Archived && c.page.Archived {
		return write("", "archive", "页面归档，退出当前目录与检索")
	}
	return work.logEntryChanges(ctx, c, write)
}

func (work *Workspace) logEntryChanges(ctx context.Context, c *candidate, write func(string, string, string) error) error {
	old := lo.KeyBy(c.oldEntries, func(e *entry) string { return e.Id })
	logged := false
	for _, e := range c.entries {
		prior := old[e.Id]
		delete(old, e.Id)
		if reflect.DeepEqual(prior, e) {
			continue
		}
		op, why := changeReason(prior, e)
		if e.Quality != "questioned" {
			if err := ops.SpaceID(c.page.SpaceId).PageKey(c.page.PageKey).InvalidReview(ctx, work.store.Q(ctx), e.Id); err != nil {
				return err
			}
		}
		if err := write(e.Id, op, why); err != nil {
			return err
		}
		logged = true
	}
	for id := range old {
		if err := work.forgetEntry(ctx, c.page, id); err != nil {
			return err
		}
		if err := write(id, "retract", "证据已移除或板块已退役"); err != nil {
			return err
		}
	}
	if !logged && len(old) == 0 {
		return write("", "migrate", "页面元信息、归档状态或展示顺序已变更")
	}
	return nil
}

func changeReason(prior, e *entry) (string, string) {
	if prior == nil {
		return "add", "新增原稿证据"
	}
	if len(prior.Evidence) < len(e.Evidence) {
		return "merge", "合并同一结论的独立证据"
	}
	return "update", "原文、适用范围或蓝图已更新"
}
func (work *Workspace) forgetEntry(ctx context.Context, page *domain.WikiPage, id string) error {
	q := work.store.Q(ctx)
	key := ops.SpaceID(page.SpaceId).PageKey(page.PageKey)
	if err := key.InvalidReview(ctx, q, id); err != nil {
		return err
	}
	return key.MarkRetiredEntry(ctx, q, id)
}
func (work *Workspace) publishPointer(ctx context.Context, s Snapshot, pub Publication) error {
	if s.Route == "" {
		return work.store.Publish(ctx, s.ID, pub)
	}
	return ops.SourceID(s.ID).SchemaID(pub.Schema).
		Cursor(pub.Cursor).PageID(pub.ID).PageVersion(pub.Version).
		RouteKey(s.Route).SchemaVersion(pub.SchemaVersion).
		PublishRoute(ctx, work.store.Q(ctx))
}
func (p *publicationPlan) clearObsoleteRoutes(ctx context.Context, db domain.Statements) error {
	if len(p.pointers) == 0 {
		return nil
	}
	used := make(map[string]bool, len(p.pointers))
	for _, c := range p.current {
		for _, d := range c.documents {
			used[d.snap.pointer()] = true
		}
	}
	for key := range p.pointers {
		if used[key] {
			continue
		}
		id, route, _ := strings.Cut(key, "#")
		if route == "" {
			if err := db.Q(ctx).ClearPointer(ctx, id); err != nil {
				return err
			}
		} else if err := ops.SourceID(id).ClearOldRoute(ctx, db.Q(ctx), route); err != nil {
			return err
		}
	}
	return nil
}
