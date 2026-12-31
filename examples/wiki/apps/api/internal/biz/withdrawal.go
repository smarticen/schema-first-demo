package biz

import (
	"context"
	"maps"
	"slices"
	"strings"

	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"github.com/samber/lo"
)

// Evaluate the same plan for preview and execution. The latter regenerates
// it inside the write transaction. Pending blueprints do not affect revocation.
type withdrawal struct {
	*publicationPlan
	id       string
	lost     map[string]bool
	affected map[string]bool
	blocked  map[string]bool
	counts   map[string]int32
}

func (work *Workspace) ApplyPreviewWithdrawal(ctx context.Context, req *source.PreviewWithdrawalRequest, out *source.PreviewWithdrawalResponse) error {
	s, err := work.sourceForRead(ctx, uuidFrom(req.SourceId))
	if err != nil || s.SpaceId != req.SpaceId {
		return domain.ErrSourceNotFound
	}
	docs, err := work.family(ctx, s)
	if err != nil {
		return err
	}
	w, err := work.retraction(ctx, s, docs)
	if err != nil {
		return err
	}
	hidden, err := work.suspendedPages(ctx, s.SpaceId)
	if err != nil {
		return err
	}
	w.visibleImpact(out, hidden)
	for _, doc := range docs {
		if w.blocked[doc.ID.String()] {
			continue
		}
		count, err := queryCount(work.store.Q(ctx).WithdrawMedia(ctx, doc.ID.String()))
		out.Media, err = queryCount(int64(out.Media)+int64(count), err)
		if err != nil {
			return err
		}
		out.Documents++
	}
	return nil
}

// The private plan still revokes every member. Show only pages that have
// independent readable support, never a mixed title supplied by a held source.
func (w *withdrawal) visibleImpact(out *source.PreviewWithdrawalResponse, hidden map[string]bool) {
	for _, key := range slices.Sorted(maps.Keys(w.affected)) {
		page := w.old[key]
		if hidden[page.ID.String()] {
			continue
		}
		mixed := slices.ContainsFunc(page.SourceRefs, w.held)
		if mixed && w.counts[key] == 0 && !slices.ContainsFunc(page.SourceRefs, w.visibleLoss) {
			continue
		}
		out.Pages++
		out.Entries += w.counts[key]
		if !mixed && len(out.AffectedTitles) < 50 {
			out.AffectedTitles = append(out.AffectedTitles, page.Title)
		}
	}
}

func (w *withdrawal) held(ref string) bool {
	id, _, ok := strings.Cut(ref, "@")
	return ok && w.blocked[id]
}

func (w *withdrawal) visibleLoss(ref string) bool {
	return !w.held(ref) && w.belongs(ref)
}

// An affected joint proof is visible only when its complete group is readable.
func (w *withdrawal) visibleEntry(e *entry) bool {
	if e == nil {
		return false
	}
	affected := func(refs []string) bool {
		return !slices.ContainsFunc(refs, w.held) && slices.ContainsFunc(refs, w.belongs)
	}
	if len(e.Support) == 0 {
		return affected(e.Evidence)
	}
	return slices.ContainsFunc(e.Support, func(g *wiki.EvidenceGroup) bool { return g != nil && affected(g.Required) })
}

type pendingWithdrawalKey struct{}

type pendingWithdrawal struct {
	source *domain.Source
	plan   *withdrawal
}

func (work *Workspace) BeforeDeleteSource(ctx context.Context, id uuid.UUID) (context.Context, error) {
	s, err := work.sources.GetSource(ctx, id)
	if err != nil {
		return ctx, err
	}
	if s.SourceType == "library" || s.SourceType == "file" || s.SourceType == "reference" {
		return ctx, invalid("请在文档库中移除这份原稿")
	}
	if err = work.independentSource(ctx, id.String()); err != nil {
		return ctx, err
	}
	if isRoot(s) {
		return ctx, work.withdrawFamily(ctx, s)
	}
	w, err := work.retraction(ctx, s, []*domain.Source{s})
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, pendingWithdrawalKey{}, pendingWithdrawal{source: s, plan: w}), nil
}

func (work *Workspace) AfterDeleteSource(ctx context.Context, _ uuid.UUID) error {
	pending, ok := ctx.Value(pendingWithdrawalKey{}).(pendingWithdrawal)
	if !ok {
		return nil
	}
	if err := work.retireDocumentMeta(ctx, pending.source); err != nil {
		return err
	}
	return pending.plan.withdraw(ctx, work)
}

func (work *Workspace) family(ctx context.Context, s *domain.Source) ([]*domain.Source, error) {
	if !isRoot(s) {
		return []*domain.Source{s}, nil
	}
	r := importRun{work: work, root: s, id: s.ID.String()}
	items, err := work.activeConnectorItems(ctx, r.id)
	if err != nil {
		return nil, err
	}
	return lo.MapErr(items, func(item *source.ConnectorItem, _ int) (*domain.Source, error) {
		return r.owned(ctx, item)
	})
}
func (work *Workspace) withdraw(ctx context.Context, s *domain.Source) error {
	if err := work.withdrawFamily(ctx, s); err != nil || !isRoot(s) {
		return err
	}
	return work.sources.DeleteSource(ctx, s.ID)
}

func (work *Workspace) withdrawFamily(ctx context.Context, s *domain.Source) error {
	docs, err := work.family(ctx, s)
	if err != nil {
		return err
	}
	if err = work.withdrawGroup(ctx, s, docs); err != nil || !isRoot(s) {
		return err
	}
	if err = work.store.Q(ctx).RemoveParentIssues(ctx, s.ID.String()); err != nil {
		return err
	}
	return ops.SpaceID(s.SpaceId).WithdrawObligations(ctx, work.store.Q(ctx), s.ID.String())
}
func (work *Workspace) retireDocumentMeta(ctx context.Context, s *domain.Source) error {
	space, id := s.SpaceId, s.ID.String()
	if err := work.store.Q(ctx).RetireMirror(ctx, id); err != nil {
		return err
	}
	if err := ops.SpaceID(space).WithdrawObligations(ctx, work.store.Q(ctx), id); err != nil {
		return err
	}
	return ops.SpaceID(space).DeleteIssues(ctx, work.store.Q(ctx), id)
}
func (work *Workspace) withdrawGroup(ctx context.Context, s *domain.Source, docs []*domain.Source) error {
	if len(docs) == 0 {
		return nil
	}
	w, err := work.retraction(ctx, s, docs)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err = work.sources.DeleteSource(ctx, doc.ID); err != nil {
			return err
		}
		if err = work.retireDocumentMeta(ctx, doc); err != nil {
			return err
		}
	}
	return w.withdraw(ctx, work)
}

func (w *withdrawal) withdraw(ctx context.Context, work *Workspace) error {
	if err := w.apply(ctx, work); err != nil {
		return err
	}
	return work.store.Log(ctx, w.space, User(ctx).Email, "source.withdraw", w.id)
}

func (work *Workspace) retraction(ctx context.Context, s *domain.Source, docs []*domain.Source) (*withdrawal, error) {
	lost, err := work.lostSources(ctx, s.SpaceId, docs)
	if err != nil {
		return nil, err
	}
	return work.planWithdrawal(ctx, s.SpaceId, s.ID.String(), lost)
}

func (work *Workspace) planWithdrawal(ctx context.Context, space, cause string, lost map[string]bool) (*withdrawal, error) {
	p := planFor(space, &evolution{})
	if err := p.loadPrevious(ctx, work); err != nil {
		return nil, err
	}
	blocked, err := work.suspendedLibrary(ctx, space)
	if err != nil {
		return nil, err
	}
	w := &withdrawal{publicationPlan: p, id: cause, lost: lost, affected: map[string]bool{}, blocked: blocked, counts: map[string]int32{}}
	if !w.touchesPages() {
		return w, nil
	}
	types, err := publishedDefinitions(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	history, err := loadSchemaHistory(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	p.schema = &evolution{published: types, queued: types, ledger: history}
	for key, page := range p.old {
		if err = w.preparePage(ctx, work, key, page); err != nil {
			return nil, err
		}
	}
	w.prune()
	return w, nil
}

// Check all pages, including archives. Reading the structured references
// covers escaped identifiers without interpreting ordinary Markdown text
// (including JSON-escaped ">" characters) as a possible dependency.
func (w *withdrawal) touchesPages() bool {
	for _, page := range w.old {
		if slices.ContainsFunc(page.SourceRefs, w.belongs) {
			return true
		}
		c, err := pageCandidate(page)
		if err != nil || slices.ContainsFunc(c.entries, w.referencesLost) || slices.ContainsFunc(c.facts, w.fieldLost) {
			return true
		}
	}
	return false
}

func (w *withdrawal) fieldLost(f *wiki.AttributeFact) bool {
	return f == nil || slices.ContainsFunc(f.Evidence, w.belongs)
}

func (w *withdrawal) sourceLost(e *entry) bool {
	return e == nil || slices.ContainsFunc(e.Evidence, w.belongs) || slices.ContainsFunc(e.Support, func(g *wiki.EvidenceGroup) bool {
		return g == nil || slices.ContainsFunc(g.Required, w.belongs)
	})
}

func (w *withdrawal) referencesLost(e *entry) bool {
	return w.sourceLost(e) || slices.ContainsFunc(e.Scopes, func(s *scope) bool {
		return s == nil || slices.ContainsFunc(s.ContextEvidence, w.belongs)
	})
}

func (w *withdrawal) preparePage(ctx context.Context, work *Workspace, key string, old *domain.WikiPage) error {
	copy := *old
	c := &candidate{previous: old, page: &copy, schema: w.archivedSchema(old)}
	if err := c.decodePrior(); err != nil {
		return err
	}
	if err := c.reuse(); err != nil {
		// An unverifiable legacy representation cannot be retained.
		w.affected[key] = true
		return nil
	}
	w.current[key] = c
	if !slices.ContainsFunc(old.SourceRefs, w.belongs) && !slices.ContainsFunc(c.entries, w.sourceLost) && !slices.ContainsFunc(c.facts, w.fieldLost) {
		return nil
	}
	w.affected[key] = true
	c.entries = slices.DeleteFunc(c.entries, func(e *entry) bool {
		if !w.sourceLost(e) {
			return false
		}
		if w.visibleEntry(e) {
			w.counts[key]++
		}
		return !remainingSupport(e, w.belongs)
	})
	c.stripFacts(w.belongs)
	w.rebuildFields(c)
	if len(c.entries) == 0 {
		return nil
	}
	return w.recoverTitle(ctx, work, c)
}

// A display title can itself be a fact supplied by a withdrawn record.
// Recover it from a remaining occurrence of this exact identity.
func (w *withdrawal) recoverTitle(ctx context.Context, work *Workspace, c *candidate) error {
	refs := lo.FlatMap(c.entries, func(e *entry, _ int) []string { return e.Evidence })
	if len(refs) > 0 && lo.EveryBy(refs, w.held) {
		// Keep the topic identity through a temporary hold, without persisting
		// a name derived from the withdrawn source.
		c.page.Title, c.page.Quality = "原件权限待核对", "pending"
		return nil
	}
	for _, key := range distinctVersions(refs) {
		id, cursor, _ := strings.Cut(key, "@")
		if w.blocked[id] {
			continue
		}
		snap, err := work.Read(ctx, w.space, id, cursor)
		if err != nil {
			return err
		}
		routes, err := snap.routes()
		if err != nil {
			continue
		}
		for _, route := range routes {
			identity, title, ok := w.identify(c.schema, route)
			if ok && c.page.IdentityKey == identity.name && title != "" {
				c.page.Title = title
				return nil
			}
		}
	}
	// A legacy page without a reproducible title cannot keep an old name.
	delete(w.current, c.page.PageKey)
	return nil
}

func (w *withdrawal) belongs(ref string) bool {
	id, _, ok := strings.Cut(ref, "@")
	return ok && w.lost[id]
}

// Never split a joint proof into individual sufficient fragments.
func remainingSupport(e *entry, lost func(string) bool) bool {
	if len(e.Support) == 0 && len(e.Evidence) == 1 {
		e.Support = []*wiki.EvidenceGroup{{Required: slices.Clone(e.Evidence), Excerpt: e.Text}}
	}
	e.Support = slices.DeleteFunc(e.Support, func(g *wiki.EvidenceGroup) bool {
		return g == nil || len(g.Required) == 0 || slices.ContainsFunc(g.Required, lost)
	})
	e.Evidence = lo.Uniq(lo.FlatMap(e.Support, func(g *wiki.EvidenceGroup, _ int) []string { return g.Required }))
	retainMedia(e)
	if e.SourceIdentity != "" {
		pointer, _, _ := strings.Cut(e.SourceIdentity, "/")
		id := versionKey(pointer)
		if !slices.ContainsFunc(e.Evidence, func(ref string) bool { return strings.HasPrefix(ref, id+"@") }) {
			e.SourceIdentity = ""
		}
	}
	e.Quality, e.ReviewNote = "quoted", ""
	return len(e.Evidence) > 0
}
func (p *publicationPlan) rebuildFields(c *candidate) {
	// Replay exactly the surviving observations using the compiler's merge
	// rules. A comparison policy is evidence too, never sticky page state.
	c.page.Attributes = map[string]string{}
	c.page.Comparisons = lo.FilterSliceToMap(c.facts, func(f *wiki.AttributeFact) (string, string, bool) {
		return f.Key, f.Comparison, f.Comparison != ""
	})
	if c.page.Quality != "pending" {
		c.page.Quality = "current"
	}
	remaining := c.facts
	c.facts = nil
	for _, fact := range remaining {
		if propertyByKey(c.schema, fact.Key) == nil {
			continue
		}
		id, _, _ := splitRef(fact.Evidence[0])
		p.mergeFact(c, id, fact)
	}
	c.page.AttributeFacts = definitionJSON(c.facts)
}

// Monotone pruning on a finite graph. A surviving alternative relation
// satisfies a multi-target dependency. Informational links are rewritten later.
func (w *withdrawal) prune() {
	for before := -1; before != len(w.current); {
		before = len(w.current)
		maps.DeleteFunc(w.current, func(key string, c *candidate) bool {
			if w.supported(c) {
				return false
			}
			w.affected[key] = true
			return true
		})
	}
	w.adjudicate()
	for key, c := range w.current {
		changed := c.page.Quality != c.previous.Quality || !sameEntries(definitionJSON(c.entries), c.previous.Entries)
		if c.rewriteEntries(func(text string) string {
			rewritten, err := w.links(text)
			if err != nil {
				return internalLink.ReplaceAllString(text, "$2")
			}
			return rewritten
		}) || changed {
			w.affected[key] = true
		}
	}
}
func (w *withdrawal) supported(c *candidate) bool {
	if len(c.entries) == 0 {
		return false
	}
	if c.schema == nil {
		return true
	}
	for _, f := range c.schema.Properties {
		if propertyControl(f) == "relation" {
			w.pruneRelation(c, f)
		}
		if f.Required && c.page.Attributes[f.Key] == "" {
			return false
		}
	}
	for _, b := range c.schema.Blocks {
		if b.Required && !slices.ContainsFunc(c.entries, func(e *entry) bool { return e.BlockKey == b.Key }) {
			return false
		}
	}
	return len(c.entries) > 0 && w.checkAttributes(c) == nil && w.refreshScopes(c) == nil
}
func (w *withdrawal) pruneRelation(c *candidate, f *property) {
	values := choices(c.page.Attributes[f.Key])
	before := len(values)
	values = slices.DeleteFunc(values, func(ref string) bool { return w.current[ref] == nil })
	if len(values) == before {
		return
	}
	w.affected[c.page.PageKey] = true
	if len(values) == 0 {
		delete(c.page.Attributes, f.Key)
	} else {
		c.page.Attributes[f.Key] = packChoices(values)
	}
	if f.Applicability {
		c.entries = slices.DeleteFunc(c.entries, func(e *entry) bool {
			e.Scopes = slices.DeleteFunc(e.Scopes, func(row *scope) bool { return row.Subject != "" && !slices.Contains(values, row.Subject) })
			return len(e.Scopes) == 0
		})
	}
	c.facts = slices.DeleteFunc(c.facts, func(fact *wiki.AttributeFact) bool {
		if fact.Key != f.Key {
			return false
		}
		keep := slices.DeleteFunc(choices(fact.Value), func(v string) bool { return !slices.Contains(values, v) })
		fact.Value = packChoices(keep)
		return len(keep) == 0
	})
	c.page.AttributeFacts = definitionJSON(c.facts)
}
func (w *withdrawal) write(ctx context.Context, work *Workspace, key string) error {
	q := work.store.Q(ctx)
	space := ops.SpaceID(w.space)
	if err := space.RemoveIssuePage(ctx, q, key); err != nil {
		return err
	}
	if err := space.RemoveReviews(ctx, q, key); err != nil {
		return err
	}
	c := w.current[key]
	if c == nil {
		if err := work.removeProjection(ctx, w.old[key]); err != nil {
			return err
		}
		if err := space.OldKey(key).Redirect(ctx, q, ""); err != nil {
			return err
		}
	} else if err := w.updatePage(ctx, work, key, c); err != nil {
		return err
	}
	return work.logChange(ctx, w.old[key], "withdraw/"+w.id, "", "retract", "来源权限撤销或文档移除")
}

func (w *withdrawal) updatePage(ctx context.Context, work *Workspace, key string, c *candidate) error {
	for _, e := range c.entries {
		if e.Quality != "conflict" {
			e.Quality = "quoted"
		}
		e.ReviewNote = ""
	}
	if err := w.writeIssues(ctx, work.store, key); err != nil {
		return err
	}
	if err := c.order(); err != nil {
		return err
	}
	c.render()
	if err := work.updateProjection(ctx, c.page, c.entries, c.schema); err != nil {
		return err
	}
	return work.logChanges(ctx, "withdraw/"+w.id, c)
}
