package biz

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/santhosh-tekuri/jsonschema/v6"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type identity struct{ schema, name string }
type inputDocument struct {
	snap     Snapshot
	previous Publication
	reuse    bool
}
type candidate struct {
	page       *gen.WikiPage
	schema     *blueprint
	previous   *gen.WikiPage
	documents  []inputDocument
	entries    []*wiki.KnowledgeEntry
	oldEntries []*wiki.KnowledgeEntry
	attrs      []map[string]string
	keep       bool
	facts      []*wiki.AttributeFact
}

// This plan is request-local. The only durable Wiki is the result of commit.
type publicationPlan struct {
	space                  string
	schema                 *evolution
	strategies             map[string]string
	generation, inputs     int64
	access, publishedInput int64
	runID                  string
	registry, nextRegistry topicRegistry
	names, priorNames      topicNames
	priorRedirects         map[string]string
	ledger                 *evidenceSnapshot
	starting               *initialImport
	selector               *typeSelector
	sectionChoices         map[string]*section
	priorPlacements        map[string]Snapshot
	inventory              *inventory
	retiredEntries         map[string]map[string]bool
	reviews                map[[2]string]review
	validators             map[string]*jsonschema.Schema
	old                    map[string]*gen.WikiPage
	byID                   map[string]*gen.WikiPage
	byIdentity             map[identity]string
	current                map[string]*candidate
	identity               map[identity]*candidate
	redirects              map[string]string
	pointers               map[string]Publication
	frozen                 map[string]Snapshot
	history                map[string]Snapshot
	issues                 []*meta.GovernanceIssue
	skipped                map[string]bool
	failed                 []string
	first                  error
}

func planFor(space string, e *evolution) *publicationPlan {
	p := &publicationPlan{
		space: space, schema: e, strategies: map[string]string{}, retiredEntries: map[string]map[string]bool{}, reviews: map[[2]string]review{}, validators: map[string]*jsonschema.Schema{},
		byID: map[string]*gen.WikiPage{}, byIdentity: map[identity]string{}, old: map[string]*gen.WikiPage{}, current: map[string]*candidate{}, identity: map[identity]*candidate{},
		redirects: map[string]string{}, pointers: map[string]Publication{}, frozen: map[string]Snapshot{}, history: map[string]Snapshot{}, skipped: map[string]bool{},
	}
	for _, change := range e.plan() {
		p.strategies[change.SchemaId] = change.Strategy
	}
	return p
}

func invalidateRevision(ctx context.Context, db queries.Querier, space ops.SpaceID, id ops.SourceID, cursor string) error {
	return db.MarkOutdated(ctx, queries.MarkOutdatedParams{
		SpaceID:         string(space),
		SourceID:        textParam(string(id)),
		CurrentSource:   textParam(string(id)),
		CurrentRevision: textParam(cursor),
	})
}

func (work *Workspace) markOutdated(ctx context.Context, space string, snap Snapshot) error {
	if err := invalidateRevision(ctx, work.store.Q(ctx), ops.SpaceID(space), ops.SourceID(snap.ID), snap.Cursor); err != nil {
		return err
	}
	return work.invalidateCopies(ctx, snap)
}

func (work *Workspace) compile(ctx context.Context, run *Run, full bool, ids []string) ([]string, error) {
	// Phase A commits successful raw versions even if the later Wiki fails.
	syncFailures, reason, err := work.synchronize(ctx, run, full, ids)
	if err != nil {
		return nil, err
	}
	run.Reason = reason
	if failed, e := work.syncLocal(ctx, run.Space, full, ids); e != nil {
		return append(failed, syncFailures...), e
	}
	if err = work.setPhase(ctx, run, "compile"); err != nil {
		return syncFailures, err
	}
	p, err := work.freeze(ctx, run.Space, full, ids)
	if err != nil {
		return nil, err
	}
	if !full && p.clean() {
		retry, err := work.mustRetry(ctx, run)
		if err != nil {
			return nil, err
		}
		if !retry {
			return syncFailures, nil
		}
	}
	if p.first == nil {
		p.preparePublication(ctx, work, run.ID)
	}
	failed := p.failed
	if !mayRecordPublication(len(failed)) {
		return append(failed, syncFailures...), p.first
	}
	if err = work.setPhase(ctx, run, "publish"); err != nil {
		return syncFailures, err
	}
	return work.publishChecked(ctx, run, p, syncFailures)
}

func (p *publicationPlan) preparePublication(ctx context.Context, work *Workspace, runID string) {
	if err := p.applySelections(ctx, work); err != nil {
		p.fail("", err)
		return
	}
	if err := p.applySectionHints(ctx, work); err != nil {
		p.fail("", err)
		return
	}
	p.runID = runID
	p.build()
	if p.first == nil {
		if err := p.compileEvidence(); err != nil {
			p.fail("", err)
		}
	}
}

func (work *Workspace) freeze(ctx context.Context, space string, full bool, ids []string) (*publicationPlan, error) {
	var p *publicationPlan
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.catchUpDeclarations(ctx, space); err != nil {
			return err
		}
		e, err := work.evolution(ctx, space)
		if err != nil {
			return err
		}
		if issues := e.queued.problems(); len(issues) > 0 {
			return invalid(strings.Join(issues, "；"))
		}
		if err = e.verifyCoverage(); err != nil {
			return err
		}
		p = planFor(space, e)
		p.selector = typeSelection()
		if err = p.loadPrevious(ctx, work); err != nil {
			return err
		}
		if err = work.freezeSources(ctx, p, full, ids); err != nil {
			return err
		}
		if err = p.loadRegistry(ctx, work); err != nil {
			return err
		}
		if err := p.loadHistory(ctx, work); err != nil {
			return err
		}
		return p.loadFence(ctx, work.store)
	})
	return p, err
}

func (work *Workspace) freezeSources(ctx context.Context, p *publicationPlan, full bool, ids []string) error {
	space := p.space
	sources, err := work.originals(ctx, space)
	if err != nil {
		return err
	}
	if p.inventory, err = work.loadInventory(ctx, space); err != nil {
		return err
	}
	// Resolve possible declaration fences before deciding which originals
	// can be classified as ordinary prose.
	if err = p.inventory.checkEvidence(ctx, work.store); err != nil {
		return err
	}
	// All members of an entity and all cross-type dependencies are frozen,
	// even when only a subset has been marked for a forced retry.
	for _, source := range sources {
		if !p.usableSource(source) {
			continue
		}
		rebuild := forceSync(full, ids, source.ID.String())
		if err = work.compileSource(ctx, p, source, rebuild); err != nil {
			p.fail(source.ID.String(), fmt.Errorf("%s: %w", source.Name, err))
		}
	}
	return nil
}

func (p *publicationPlan) usableSource(src *gen.Source) bool {
	return !isRoot(src) && src.SyncCursor != "" && !p.inventory.invalid[src.ID.String()]
}

func (p *publicationPlan) fail(id string, err error) {
	if p.first == nil {
		p.first = err
	}
	if id == "" {
		id = "*"
	}
	if !slices.Contains(p.failed, id) {
		p.failed = append(p.failed, id)
	}
}

func (p *publicationPlan) loadPrevious(ctx context.Context, work *Workspace) error {
	pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", p.space), gen.ListLimit(100000))
	if err != nil {
		return err
	}
	total, err := work.store.Q(ctx).PageCount(ctx, p.space)
	if err != nil {
		return err
	}
	if total != int64(len(pages)) {
		return invalid("已发布页面清单不完整，已中止变更")
	}
	for _, page := range pages {
		p.old[page.PageKey] = page
		p.byID[page.ID.String()] = page
		if !page.Archived && page.IdentityKey != "" {
			id := identity{page.SchemaId, page.IdentityKey}
			if p.byIdentity[id] != "" {
				return invalid("当前已发布的页面身份不唯一")
			}
			p.byIdentity[id] = page.PageKey
		}
	}
	if err = p.loadRedirects(ctx, work); err != nil {
		return err
	}
	p.priorRedirects = maps.Clone(p.redirects)
	if err := readRows(work.store.Q(ctx).RoutePointers(ctx, p.space)).each(func(record queries.PublicationRoute) error {
		var pub Publication
		var id, key string
		id = record.SourceID
		key = record.RouteKey
		pub.ID = record.PageID
		pub.Cursor = record.Cursor
		pub.Version = record.PageVersion
		pub.Schema = record.SchemaID
		pub.SchemaVersion = record.SchemaVersion
		p.pointers[id+"#"+key] = pub
		return nil
	}); err != nil {
		return err
	}
	return readRows(work.store.Q(ctx).SourcePointers(ctx, p.space)).each(func(record queries.Publication) error {
		var pub Publication
		var id string
		id = record.SourceID
		pub.ID = record.PageID
		pub.Cursor = record.Cursor
		pub.Version = record.PageVersion
		pub.Schema = record.SchemaID
		pub.SchemaVersion = record.SchemaVersion
		p.pointers[id] = pub
		return nil
	})
}

func (p *publicationPlan) loadRedirects(ctx context.Context, work *Workspace) error {
	return readRows(work.store.Q(ctx).Redirects(ctx, p.space)).each(func(record queries.RedirectsRow) error {
		p.redirects[record.OldKey] = record.NewKey
		return nil
	})
}

func (p *publicationPlan) verifyFrozen(ctx context.Context, work *Workspace) error {
	current := map[string]string{}
	err := readRows(work.store.Q(ctx).CurrentSources(ctx, p.space)).each(func(record queries.CurrentSourcesRow) error {
		current[record.ID] = record.SyncCursor
		return nil
	})
	if err != nil {
		return err
	}
	for id, snap := range p.frozen {
		if current[id] != snap.Cursor {
			return invalid("冻结的原稿已更新或撤回，请重试")
		}
	}
	return nil
}

func reusePublication(full bool, published, current string, schemaVersion, version int64) bool {
	return !full && published == current && schemaVersion == version
}

func (work *Workspace) compileSource(ctx context.Context, p *publicationPlan, source *gen.Source, full bool) error {
	snap, err := work.Read(ctx, source.SpaceId, source.ID.String(), source.SyncCursor)
	if err != nil {
		return err
	}
	if full && storedDocument(source) {
		if err = indexDraft(ctx, work.store, source.SpaceId, snap); err != nil {
			return err
		}
	}
	p.frozen[snap.ID] = snap
	parts, err := snap.routes()
	if err != nil {
		return err
	}
	for _, part := range parts {
		if err := p.compilePart(part, full); err != nil {
			return err
		}
	}
	return nil
}

func (p *publicationPlan) compilePart(snap Snapshot, full bool) error {
	pub := p.pointers[snap.pointer()]
	priorIssues := len(p.issues)
	schema, skip, err := p.route(snap, pub)
	if err != nil {
		return err
	}
	if schema == nil && len(p.issues) == priorIssues && p.queueSelection(snap, pub, skip) {
		return nil
	}
	if skip {
		p.skipped[snap.ID] = true
		return nil
	}
	version := int64(0)
	if schema != nil {
		version = schema.Version
		strategy := p.strategies[schema.Id]
		if schema.Id == pub.Schema && (strategy == "" || strategy == "lazy") {
			version = pub.SchemaVersion
		}
	}
	reuse := reusePublication(full, pub.Cursor, snap.Cursor, pub.SchemaVersion, version)
	return p.group(schema, inputDocument{snap: snap, previous: pub, reuse: reuse})
}

func (p *publicationPlan) build() {
	p.reserveAddresses()
	p.preserve()
	if err := p.planTopics(); err != nil {
		p.fail("", err)
	}
	if p.first != nil {
		return
	}
	p.preparePages()
	if p.first == nil {
		p.linkMentions()
	}
}

func (p *publicationPlan) reject(c *candidate, err error) {
	id := ""
	if len(c.documents) > 0 {
		id = c.documents[0].snap.ID
	}
	p.fail(id, fmt.Errorf("%s: %w", c.page.Title, err))
}

func (p *publicationPlan) loadHistory(ctx context.Context, work *Workspace) error {
	for _, page := range p.old {
		for _, ref := range distinctVersions(page.SourceRefs) {
			id, cursor, _ := strings.Cut(ref, "@")
			if p.frozen[id].Cursor == cursor || p.history[ref].ID != "" {
				continue
			}
			snap, err := work.Read(ctx, p.space, id, cursor)
			if err != nil {
				return err
			}
			p.history[ref] = snap
		}
	}
	return nil
}
