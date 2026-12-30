package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type factWorld struct {
	catalog *factCatalog
	inv     *inventory
	now     *evidenceSnapshot
}

func (work *Workspace) factWorld(ctx context.Context, space string) (*factWorld, error) {
	types, err := publishedDefinitions(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	return work.fullWorld(ctx, space, types)
}

func (work *Workspace) fullWorld(ctx context.Context, space string, types definitions) (*factWorld, error) {
	registry, err := loadTopics(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	catalog, err := newFactCatalog(types, registry)
	if err != nil {
		return nil, err
	}
	if err = catalog.read(ctx, work.store, space); err != nil {
		return nil, err
	}
	inv, err := work.loadInventory(ctx, space)
	if err != nil {
		return nil, err
	}
	if err = inv.checkEvidence(ctx, work.store); err != nil {
		return nil, err
	}
	catalog.dropSuperseded(inv)
	// A bad row blocks publication. At delivery its topic (or the entire
	// space if unknown) remains pending, without hiding unrelated facts.
	now, _ := inv.project(catalog)
	return &factWorld{catalog, inv, now}, nil
}

func selector(k factKey) *retrieve.FactSelector {
	out := &retrieve.FactSelector{TopicId: k.Topic, QuestionId: k.Question, OwnerId: k.Owner, Primary: (*retrieve.Point)(k.Primary)}
	for _, d := range k.Axes {
		out.Axes = append(out.Axes, (*retrieve.Dimension)(d))
	}
	return out
}
func requestedFact(f *retrieve.FactSelector) factKey {
	k := factKey{Topic: f.TopicId, Question: f.QuestionId, Owner: f.OwnerId, Primary: (*meta.Point)(f.Primary)}
	for _, d := range f.Axes {
		k.Axes = append(k.Axes, (*meta.Dimension)(d))
	}
	return k
}

type factView struct {
	budget  int
	visible func([]string) bool
}

func (v factView) fits(group []string) bool {
	return len(group) > 0 && len(group) <= v.budget && (v.visible == nil || v.visible(group))
}

func (c *factCatalog) describe(k factKey) *retrieve.FactDecision {
	q, _ := c.Question(k.Question)
	out := &retrieve.FactDecision{Key: selector(k), TopicTitle: c.topics[k.Topic].title, OwnerTitle: c.topics[k.Owner].title, QuestionLabel: q.Label, QuestionMeaning: q.Meaning}
	if out.QuestionMeaning == "" {
		out.QuestionMeaning = q.Label
	}
	if k.Primary.Kind != "member" {
		return out
	}
	set, ok := c.OwnedSet(k.Owner, k.Primary.SetId)
	if !ok {
		return out
	}
	for _, b := range set.Branches {
		if b.Id != k.Primary.BranchId {
			continue
		}
		out.BranchLabel = b.Label
		for _, m := range b.Members {
			if m.Id == k.Primary.MemberId {
				out.MemberLabel = m.Label
			}
		}
	}
	return out
}

func factBlocked(f *evidenceSnapshot, k factKey) bool {
	_, all := f.Pending[""]
	_, specific := f.Pending[k.Topic]
	_, owner := f.Pending[k.Owner]
	return all || specific || owner
}

func disagreement(rows []factRecord) bool {
	for _, r := range rows {
		if r.Value != rows[0].Value {
			return true
		}
	}
	return false
}

func alternatives(rows []factRecord, v factView) []*retrieve.FactAlternative {
	var result []*retrieve.FactAlternative
	seen := map[string]bool{}
	for _, r := range rows {
		group := v.group(r, r)
		if seen[r.Value] || len(group) == 0 {
			continue
		}
		seen[r.Value] = true
		result = append(result, &retrieve.FactAlternative{Value: r.Value, Evidence: group})
		v.budget -= len(group)
	}
	return result
}

// A witness must be the SAME statement with its entire group, in the last
// published set and in the complete current set. Budget and display filters
// are applied here, never to the preceding universal disagreement check.
func witness(published, current []factRecord, v factView) *factRecord {
	known := make(map[string]factRecord, len(published))
	for _, r := range published {
		known[r.Occurrence] = r
	}
	for _, r := range current {
		prior, ok := known[r.Occurrence]
		if ok && r.Value != "" && prior.Value == r.Value && prior.Key.identity() == r.Key.identity() &&
			slices.Equal(prior.Joint, r.Joint) {
			group := v.group(prior, r)
			if len(group) > 0 {
				r.Joint = group
				return &r
			}
		}
	}
	return nil
}

func (w *factWorld) decide(k factKey, v factView) *retrieve.FactDecision {
	key, err := w.catalog.normalize(k)
	if err != nil {
		return incompleteFact()
	}
	return w.decideNormalized(key, v)
}

func incompleteFact() *retrieve.FactDecision {
	return &retrieve.FactDecision{Status: "incomplete", Reason: "请核对主题、所属对象、问题和完整条件"}
}

// Resolve across all current rows before applying the caller's view.
func (w *factWorld) decideNormalized(key factKey, v factView) *retrieve.FactDecision {
	out := w.catalog.describe(key)
	index := key.identity()
	current := w.now.Rows[index]
	old := w.inv.prior
	switch {
	case factBlocked(w.now, key):
		out.Status, out.Reason = "pending", "相关来源仍在核对，暂不提供确定值"
	case factBlocked(old, key):
		out.Status, out.Reason = "pending", "来源核对后还需重新发布"
	case disagreement(current):
		out.Status, out.Reason = "conflict", "相同条件下有不同的来源声明"
		out.Alternatives = alternatives(current, v)
	case len(current) == 0:
		out.Status, out.Reason = "unknown", "没有覆盖这些条件的有效声明"
	default:
		hit := witness(old.Rows[index], current, v)
		if hit == nil {
			out.Status, out.Reason = "unavailable", "本次无法提供已发布且仍有效的整组依据"
		} else {
			out.Status, out.Value, out.Evidence = "certain", hit.Value, hit.Joint
		}
	}
	return out
}

func (work *Workspace) searchFact(ctx context.Context, q *searchSet) (*retrieve.FactDecision, error) {
	req := q.req
	if req.Fact == nil {
		return nil, nil
	}
	if req.EvidenceBudget < 0 || req.EvidenceBudget > 1024 {
		return nil, invalid("证据数量超出范围")
	}
	world, err := work.factWorld(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}
	view := factView{budget: int(req.EvidenceBudget)}
	if view.budget == 0 {
		view.budget = 64
	}
	key, err := world.catalog.normalize(requestedFact(req.Fact))
	if err != nil {
		return incompleteFact(), nil
	}
	if !q.matchesFact(world.catalog, key) {
		return &retrieve.FactDecision{Status: "incomplete", Reason: "筛选条件与问题或所属对象不一致"}, nil
	}
	if err = work.factSources(ctx, world.now.Rows[key.identity()], q); err != nil {
		return nil, err
	}
	view.visible = func(refs []string) bool {
		return !slices.ContainsFunc(refs, func(ref string) bool { return !q.allowed(ref) })
	}
	decision := world.decideNormalized(key, view)
	if err = q.collectReferences(ctx, work, world, decision, view.budget); err != nil {
		return nil, err
	}
	return decision, nil
}

func (q *searchSet) attachDecision(result *retrieve.SearchKnowledgeResponse) error {
	if result.Decision == nil {
		return nil
	}
	for _, ref := range decisionEvidence(result.Decision) {
		key, anchor, _ := strings.Cut(ref, "#")
		src := q.sources[key]
		if src == nil {
			return invalid("无法交付完整证据，请重新查询")
		}
		src.Anchors = uniqueAppend(src.Anchors, anchor)
		result.ResolvedSources[key] = src
	}
	return nil
}

func decisionEvidence(out *retrieve.FactDecision) []string {
	refs := slices.Clone(out.Evidence)
	for _, a := range out.Alternatives {
		refs = append(refs, a.Evidence...)
	}
	return refs
}
func (work *Workspace) factSources(ctx context.Context, rows []factRecord, q *searchSet) error {
	for _, row := range rows {
		for _, ref := range row.references() {
			id, cursor, _ := splitRef(ref)
			key := id + "@" + cursor
			if q.sources[key] == nil {
				s, err := work.Read(ctx, q.req.SpaceId, id, cursor)
				if err != nil {
					return err
				}
				q.sources[key] = &retrieve.ResolvedSource{SourceId: id, Version: cursor, Title: s.Name, SourceType: s.SourceType, OriginUrl: s.Origin}
			}
		}
	}
	return nil
}

// Decorate only the delivered representation. These are never serialized
// back into page storage or the index, even on a feedback operation.
func (w *factWorld) pageFacts(page *wiki.WikiPage) error {
	if page.Archived || page.TopicId == "" || len(page.Entries) == 0 {
		return nil
	}
	keys := w.keysForTopic(page.TopicId)
	byRef := map[string]*entry{}
	for _, e := range page.Entries {
		e.Facts = nil
		for _, ref := range e.Evidence {
			byRef[ref] = e
		}
	}
	for _, id := range slices.Sorted(maps.Keys(keys)) {
		d := w.decide(keys[id], factView{budget: 64})
		var result wiki.FactDecision
		if err := json.Unmarshal(definitionJSON(d), &result); err != nil {
			return err
		}
		target := page.Entries[0]
		for _, ref := range decisionEvidence(d) {
			if byRef[ref] != nil {
				target = byRef[ref]
				break
			}
		}
		target.Facts = append(target.Facts, &result)
	}
	return nil
}

func (w *factWorld) keysForTopic(topic string) map[string]factKey {
	keys := map[string]factKey{}
	for _, cut := range []*evidenceSnapshot{w.inv.prior, w.now} {
		for id, records := range cut.Rows {
			if len(records) > 0 && records[0].Key.Topic == topic {
				keys[id] = records[0].Key
			}
		}
	}
	return keys
}
