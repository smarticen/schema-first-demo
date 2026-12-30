package biz

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

func (work *Workspace) commit(ctx context.Context, run *Run, p *publicationPlan) error {
	if err := p.persistTopics(ctx, work.store); err != nil {
		return err
	}
	if err := work.store.Write(ctx, gen.QueryPublishFacts, p.space, string(definitionJSON(p.ledger))); err != nil {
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
		if err := work.store.Write(ctx, gen.QueryRedirect, p.space, from, to); err != nil {
			return err
		}
	}
	if err := work.commitIssues(ctx, p); err != nil {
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
	if err := work.store.Write(ctx, gen.QueryClearDefinitions, p.space); err != nil {
		return err
	}
	for id, t := range p.schema.queued {
		if err := work.store.Write(ctx, gen.QueryPublishFrozen, p.space, id, string(definitionJSON(t))); err != nil {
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
		if err := work.store.Write(ctx, gen.QueryAddChange, p.space, run.ID, key, "", "retract", "页面退役或证据撤回"); err != nil {
			return err
		}
		if p.redirects[key] == "" {
			p.redirects[key] = ""
		}
		run.recordPageChange(old, nil)
	}
	return nil
}

func (work *Workspace) removeProjection(ctx context.Context, page *gen.WikiPage) error {
	if err := clearPageIndex(ctx, work.store, page); err != nil {
		return err
	}
	if err := work.store.Write(ctx, gen.QueryRetireRoutes, page.ID.String()); err != nil {
		return err
	}
	if err := work.store.Write(ctx, gen.QueryClearRetiredPointers, page.ID.String()); err != nil {
		return err
	}
	if err := work.store.Write(ctx, gen.QueryRemoveReviews, page.SpaceId, page.PageKey); err != nil {
		return err
	}
	return work.pages.DeleteWikiPage(ctx, page.ID)
}

func (work *Workspace) commitIssues(ctx context.Context, p *publicationPlan) error {
	if err := work.store.Write(ctx, gen.QueryClearIssues, p.space); err != nil {
		return err
	}
	for _, issue := range p.issues {
		if err := storeIssue(ctx, work.store, p.space, issue); err != nil {
			return err
		}
	}
	return nil
}

func storeIssue(ctx context.Context, db gen.Statements, space string, issue *meta.GovernanceIssue) error {
	return db.Write(ctx, gen.QueryAddIssue, space, issue.Kind, issue.PageKey, issue.SourceId, issue.SchemaId, issue.Detail, string(definitionJSON(issue.Evidence)))
}

// Routing selects a canonical identity before this decision. An event is an
// identity, not a cursor: correcting a record updates its page just like an entity.
func createPageVersion(pageID string) bool { return pageID == "" }

func (work *Workspace) publishPage(ctx context.Context, run *Run, c *candidate) error {
	page := c.previous
	if !matchesPage(c.previous, c.page) {
		pub := Publication{}
		if page != nil {
			pub.ID = page.ID.String()
		}
		var err error
		if createPageVersion(pub.ID) {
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
	for _, doc := range c.documents {
		pub := Publication{ID: page.ID.String(), Cursor: doc.snap.Cursor, Version: page.Version, Schema: page.SchemaId}
		if c.schema != nil {
			pub.SchemaVersion = c.schema.Version
		}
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
func (run *Run) recordPageChange(before, after *gen.WikiPage) {
	run.Changed++
	if before != nil && !before.Archived && (after == nil || after.Archived) {
		run.Withdrawn++
	}
}

func clearPageIndex(ctx context.Context, db gen.Statements, page *gen.WikiPage) error {
	for _, q := range []gen.Statement{gen.QueryClearEvidence, gen.QueryClearLinks, gen.QueryClearWikiSearch} {
		if err := db.Write(ctx, q, page.SpaceId, page.PageKey); err != nil {
			return err
		}
	}
	return nil
}

func indexPage(ctx context.Context, db gen.Statements, page *gen.WikiPage, entries []*entry, t *blueprint) error {
	if err := clearPageIndex(ctx, db, page); err != nil {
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
			if err := db.Write(ctx, gen.QueryNewEvidence, page.SpaceId, page.PageKey, e.Id, id, version, anchor); err != nil {
				return err
			}
		}
	}
	for _, link := range pageEdges(page, t) {
		if err := db.Write(ctx, gen.QueryNewLink, page.SpaceId, link.From, link.To, link.Kind); err != nil {
			return err
		}
	}
	return nil
}

func pageEdges(page *gen.WikiPage, t *blueprint) []Edge {
	var edges []Edge
	for _, parts := range internalLink.FindAllStringSubmatch(page.MarkdownBody, -1) {
		key, _, _ := strings.Cut(parts[1], "#")
		edges = append(edges, Edge{page.PageKey, key, "inline"})
	}
	if t == nil {
		return edges
	}
	for _, f := range t.Properties {
		if f.ValueType != "relation" {
			continue
		}
		for _, ref := range choices(page.Attributes[f.Key]) {
			edges = append(edges, Edge{page.PageKey, ref, "relation"})
		}
	}
	return edges
}

func (work *Workspace) logChanges(ctx context.Context, run string, c *candidate) error {
	write := func(id, op, reason string) error {
		return work.store.Write(ctx, gen.QueryAddChange, c.page.SpaceId, run, c.page.PageKey, id, op, reason)
	}
	if c.previous != nil && !c.previous.Archived && c.page.Archived {
		return write("", "archive", "页面归档，退出当前目录与检索")
	}
	return work.logEntryChanges(ctx, c, write)
}

func (work *Workspace) logEntryChanges(ctx context.Context, c *candidate, write func(string, string, string) error) error {
	old := indexEntries(c.oldEntries)
	logged := false
	for _, e := range c.entries {
		prior := old[e.Id]
		delete(old, e.Id)
		if reflect.DeepEqual(prior, e) {
			continue
		}
		op, why := changeReason(prior, e)
		if e.Quality != "questioned" {
			if err := work.store.Write(ctx, gen.QueryInvalidReview, c.page.SpaceId, c.page.PageKey, e.Id); err != nil {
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

func indexEntries(entries []*entry) map[string]*entry {
	old := map[string]*entry{}
	for _, e := range entries {
		old[e.Id] = e
	}
	return old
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
func (work *Workspace) forgetEntry(ctx context.Context, page *gen.WikiPage, id string) error {
	if err := work.store.Write(ctx, gen.QueryInvalidReview, page.SpaceId, page.PageKey, id); err != nil {
		return err
	}
	return work.store.Write(ctx, gen.QueryMarkRetiredEntry, page.SpaceId, page.PageKey, id)
}
func (work *Workspace) publishPointer(ctx context.Context, s Snapshot, pub Publication) error {
	if s.Route == "" {
		return work.store.Publish(ctx, s.ID, pub)
	}
	return work.store.Write(ctx, gen.QueryPublishRoute, s.ID, s.Route, pub.ID, pub.Cursor, pub.Version, pub.Schema, pub.SchemaVersion)
}
func (p *publicationPlan) clearObsoleteRoutes(ctx context.Context, db gen.Statements) error {
	used := map[string]bool{}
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
			if err := db.Write(ctx, gen.QueryClearPointer, id); err != nil {
				return err
			}
		} else if err := db.Write(ctx, gen.QueryClearOldRoute, id, route); err != nil {
			return err
		}
	}
	return nil
}
