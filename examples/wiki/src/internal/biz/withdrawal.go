package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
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

func (work *Workspace) PreviewWithdrawal(ctx context.Context, req *source.PreviewWithdrawalRequest) (*source.PreviewWithdrawalResponse, error) {
	out := &source.PreviewWithdrawalResponse{}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		s, err := work.sourceForRead(ctx, uuidFrom(req.SourceId))
		if err != nil || s.SpaceId != req.SpaceId {
			return gen.ErrSourceNotFound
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
			var count int32
			if err := work.store.One(ctx, gen.QueryWithdrawMedia, doc.ID.String()).Scan(&count); err != nil {
				return err
			}
			out.Media += count
			out.Documents++
		}
		return nil
	})
	return out, err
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
	source *gen.Source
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
		docs, err := work.family(ctx, s)
		if err != nil {
			return ctx, err
		}
		if err = work.withdrawGroup(ctx, s, docs); err != nil {
			return ctx, err
		}
		if err = work.store.Write(ctx, gen.QueryRemoveParentIssues, s.ID.String()); err != nil {
			return ctx, err
		}
		if err = work.store.Write(ctx, gen.QueryWithdrawObligations, s.SpaceId, s.ID.String()); err != nil {
			return ctx, err
		}
		return ctx, nil
	}
	w, err := work.retraction(ctx, s, []*gen.Source{s})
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
	if err := pending.plan.apply(ctx, work); err != nil {
		return err
	}
	return work.store.Log(ctx, pending.plan.space, User(ctx).Email, "source.withdraw", pending.plan.id)
}

func (work *Workspace) family(ctx context.Context, s *gen.Source) ([]*gen.Source, error) {
	if !isRoot(s) {
		return []*gen.Source{s}, nil
	}
	items, err := work.connectorItems(ctx, s.ID.String())
	if err != nil {
		return nil, err
	}
	var docs []*gen.Source
	for _, item := range items {
		if item.State != "active" {
			continue
		}
		doc, err := work.sources.GetSource(ctx, uuidFrom(item.SourceId))
		if err != nil || doc.SpaceId != s.SpaceId || doc.Config["@parent"] != s.ID.String() {
			return nil, gen.ErrSourceNotFound
		}
		docs = append(docs, doc)
	}
	return docs, nil
}
func (work *Workspace) withdraw(ctx context.Context, s *gen.Source) error {
	docs, err := work.family(ctx, s)
	if err != nil {
		return err
	}
	if err = work.withdrawGroup(ctx, s, docs); err != nil {
		return err
	}
	if isRoot(s) {
		if err = work.store.Write(ctx, gen.QueryRemoveParentIssues, s.ID.String()); err != nil {
			return err
		}
		if err = work.store.Write(ctx, gen.QueryWithdrawObligations, s.SpaceId, s.ID.String()); err != nil {
			return err
		}
		return work.sources.DeleteSource(ctx, s.ID)
	}
	return nil
}
func (work *Workspace) hideDocument(ctx context.Context, s *gen.Source) error {
	if err := work.sources.DeleteSource(ctx, s.ID); err != nil {
		return err
	}
	return work.retireDocumentMeta(ctx, s)
}

func (work *Workspace) retireDocumentMeta(ctx context.Context, s *gen.Source) error {
	space, id := s.SpaceId, s.ID.String()
	if err := work.store.Write(ctx, gen.QueryRetireMirror, id); err != nil {
		return err
	}
	if err := work.store.Write(ctx, gen.QueryWithdrawObligations, space, id); err != nil {
		return err
	}
	return work.store.Write(ctx, gen.QueryDeleteIssues, space, id, id)
}
func (work *Workspace) withdrawGroup(ctx context.Context, s *gen.Source, docs []*gen.Source) error {
	if len(docs) == 0 {
		return nil
	}
	w, err := work.retraction(ctx, s, docs)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err = work.hideDocument(ctx, doc); err != nil {
			return err
		}
	}
	if err = w.apply(ctx, work); err != nil {
		return err
	}
	return work.store.Log(ctx, w.space, User(ctx).Email, "source.withdraw", w.id)
}

func (work *Workspace) retraction(ctx context.Context, s *gen.Source, docs []*gen.Source) (*withdrawal, error) {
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
		if err = w.preparePage(key, page); err != nil {
			return nil, err
		}
		if c := w.current[key]; c != nil && w.affected[key] && len(c.entries) > 0 {
			if err = w.recoverTitle(ctx, work, c); err != nil {
				return nil, err
			}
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
		var entries []*entry
		if len(page.Entries) > 0 && json.Unmarshal(page.Entries, &entries) != nil {
			return true
		}
		var facts []*wiki.AttributeFact
		if len(page.AttributeFacts) > 0 && json.Unmarshal(page.AttributeFacts, &facts) != nil {
			return true
		}
		if slices.ContainsFunc(entries, w.referencesLost) || slices.ContainsFunc(facts, w.fieldLost) {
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

func (w *withdrawal) preparePage(key string, old *gen.WikiPage) error {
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
	c.facts = slices.DeleteFunc(c.facts, func(f *wiki.AttributeFact) bool {
		f.Evidence = slices.DeleteFunc(f.Evidence, w.belongs)
		return len(f.Evidence) == 0
	})
	w.rebuildFields(c)
	c.page.AttributeFacts = definitionJSON(c.facts)
	return nil
}

// A display title can itself be a fact supplied by a withdrawn record.
// Recover it from a remaining occurrence of this exact identity.
func (w *withdrawal) recoverTitle(ctx context.Context, work *Workspace, c *candidate) error {
	var refs []string
	for _, e := range c.entries {
		refs = append(refs, e.Evidence...)
	}
	if len(refs) > 0 && !slices.ContainsFunc(refs, func(ref string) bool { return !w.held(ref) }) {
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
	e.Evidence = nil
	for _, g := range e.Support {
		for _, ref := range g.Required {
			e.Evidence = uniqueAppend(e.Evidence, ref)
		}
	}
	e.MediaRefs = slices.DeleteFunc(e.MediaRefs, func(ref string) bool { return !slices.Contains(e.Evidence, mediaEvidence(ref)) })
	if e.SourceIdentity != "" {
		pointer, _, _ := strings.Cut(e.SourceIdentity, "/")
		id, _, _ := strings.Cut(pointer, "#")
		if !slices.ContainsFunc(e.Evidence, func(ref string) bool { return strings.HasPrefix(ref, id+"@") }) {
			e.SourceIdentity = ""
		}
	}
	e.Quality, e.ReviewNote = "quoted", ""
	return len(e.Evidence) > 0
}
func (w *withdrawal) rebuildFields(c *candidate) {
	// Replay exactly the surviving observations using the compiler's merge
	// rules. A comparison policy is evidence too, never sticky page state.
	c.page.Attributes = map[string]string{}
	c.page.Comparisons = map[string]string{}
	if c.page.Quality != "pending" {
		c.page.Quality = "current"
	}
	remaining := c.facts
	for _, fact := range remaining {
		if fact.Comparison != "" {
			c.page.Comparisons[fact.Key] = fact.Comparison
		}
	}
	c.facts = nil
	for _, fact := range remaining {
		if propertyByKey(c.schema, fact.Key) == nil {
			continue
		}
		id, cursor, _ := splitRef(fact.Evidence[0])
		w.mergeAttributes(c, Snapshot{ID: id, Cursor: cursor}, map[string]string{fact.Key: fact.Value}, map[string]string{fact.Key: fact.Evidence[0]})
		c.facts = append(c.facts, fact)
	}
}

// Monotone pruning on a finite graph. A surviving alternative relation
// satisfies a multi-target dependency. Informational links are rewritten later.
func (w *withdrawal) prune() {
	for {
		n := len(w.current)
		for key, c := range w.current {
			if !w.supported(c) {
				w.affected[key] = true
				delete(w.current, key)
			}
		}
		if n == len(w.current) {
			break
		}
	}
	w.adjudicate()
	for key, c := range w.current {
		if c.page.Quality != c.previous.Quality || !sameEntries(definitionJSON(c.entries), c.previous.Entries) {
			w.affected[key] = true
		}
		for _, e := range c.entries {
			rewritten, err := w.links(e.Text)
			if err != nil {
				rewritten = internalLink.ReplaceAllString(e.Text, "$2")
			}
			if rewritten != e.Text {
				w.affected[key] = true
				e.Text = rewritten
			}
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
		if f.ValueType == "relation" {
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
	db := work.store
	for _, q := range []gen.Statement{gen.QueryRemoveIssuePage, gen.QueryRemoveReviews} {
		if err := db.Write(ctx, q, w.space, key); err != nil {
			return err
		}
	}
	c := w.current[key]
	if c == nil {
		if err := work.removeProjection(ctx, w.old[key]); err != nil {
			return err
		}
		if err := db.Write(ctx, gen.QueryRedirect, w.space, key, ""); err != nil {
			return err
		}
	} else if err := w.updatePage(ctx, work, key, c); err != nil {
		return err
	}
	return db.Write(ctx, gen.QueryAddChange, w.space, "withdraw/"+w.id, key, "", "retract", "来源权限撤销或文档移除")
}

func (w *withdrawal) updatePage(ctx context.Context, work *Workspace, key string, c *candidate) error {
	for _, e := range c.entries {
		if e.Quality != "conflict" {
			e.Quality = "quoted"
		}
		e.ReviewNote = ""
	}
	for _, issue := range w.issues {
		if issue.PageKey != key {
			continue
		}
		if err := storeIssue(ctx, work.store, w.space, issue); err != nil {
			return err
		}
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
