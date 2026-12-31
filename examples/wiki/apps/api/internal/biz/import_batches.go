package biz

import (
	"context"
	"maps"
	"slices"
	"strings"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	ops "example.com/wiki/internal/operations"
)

// A transaction advances the publication once. A further batch of the
// same job must present the new generation and the original input epochs.
// Do not charge a rolled-back insert to a preceding checkpoint.
func (work *Workspace) publishBatch(ctx context.Context, run *Run, p *publicationPlan, more bool) error {
	next := *run
	err := work.withSpaceGrant(ctx, p.space, func(ctx context.Context) error {
		if err := p.verifyFrozen(ctx, work); err != nil {
			return err
		}
		if err := p.commitFence(ctx, work.store); err != nil {
			return err
		}
		if err := work.commit(ctx, &next, p); err != nil {
			return err
		}
		if err := work.recordPublication(ctx, run.Space, run.ID); err != nil {
			return err
		}
		if err := work.checkpoint(ctx, &next); err != nil || !more {
			return err
		}
		return updateOneRun(ops.SpaceID(p.space).BeginPublication(ctx, work.store.Q(ctx), run.ID))
	})
	if err == nil {
		*run = next
	}
	return err
}

func (work *Workspace) publishChecked(ctx context.Context, run *Run, p *publicationPlan, failed []string) ([]string, error) {
	if p.starting != nil {
		p.ledger.Deferred = p.starting.waiting
	}
	batches := p.importBatches()
	if len(batches) < 2 {
		if err := work.publishBatch(ctx, run, p, false); err != nil {
			return failed, err
		}
		return p.reportDeferred(run, failed), nil
	}
	series := p.newSeries()
	for i, keys := range batches {
		series.stage(p, keys)
		last := i == len(batches)-1
		delta := series.cut(p, last)
		if delta == nil {
			// A question, owner or declaration still needs a later page.
			// Grow the proposed cut. Never shrink the source inventory.
			continue
		}
		if err := work.publishBatch(ctx, run, delta, !last); err != nil {
			if series.count == 0 {
				return failed, err
			}
			run.Reason = strings.TrimSpace(run.Reason + " 后续导入中止，已保留上一次成功批次。" + problemMessage(err))
			return uniqueAppend(failed, "*"), nil
		}
		series.count++
		clear(series.added)
		clear(series.topics)
	}
	return p.reportDeferred(run, failed), nil
}

// Split only additive imports. Every previously released page and its
// registration must already agree with the checked result, or a single
// atomic replacement is required.
func (p *publicationPlan) importBatches() [][]string {
	if p.starting == nil || len(p.current)-len(p.old) <= importPageBudget || len(p.redirects) != 0 {
		return nil
	}
	for key, prev := range p.old {
		if p.current[key] == nil || !matchesPage(prev, p.current[key].page) {
			return nil
		}
	}
	graph := map[string][]string{}
	for key, c := range p.current {
		if p.old[key] == nil && !c.additiveImport() {
			return nil
		}
		if err := p.importEdges(graph, key, c); err != nil {
			return nil
		}
	}
	keys := slices.Sorted(maps.Keys(p.current))
	return packComponents(keys, graph, func(k string) bool { return p.old[k] != nil })
}

func (c *candidate) additiveImport() bool {
	return c.previous == nil && len(c.documents) > 0 && !c.page.Archived
}

func (p *publicationPlan) importEdges(graph map[string][]string, key string, c *candidate) error {
	for _, e := range pageEdges(c.page, c.schema) {
		if p.current[e.To] == nil || p.old[key] != nil && p.old[e.To] == nil {
			return invalid("首次导入需要完整校验已有依赖")
		}
		if p.old[e.To] == nil {
			graph[key] = append(graph[key], e.To)
			graph[e.To] = append(graph[e.To], key)
		}
	}
	return nil
}

// Packing weakly connected components is conservative. A relation cycle
// larger than a preparation window has one visibility boundary.
func packComponents(keys []string, graph map[string][]string, prior func(string) bool) [][]string {
	seen := map[string]bool{}
	var result [][]string
	var batch []string
	for _, key := range keys {
		if seen[key] || prior(key) {
			continue
		}
		component := expandComponent([]string{key}, graph, seen)
		if len(batch) > 0 && len(batch)+len(component) > importPageBudget {
			result = append(result, batch)
			batch = nil
		}
		batch = append(batch, component...)
	}
	if len(batch) > 0 {
		result = append(result, batch)
	}
	return result
}

// Include every seed and traverse each new key once, preserving edge order.
// For import batches the graph is undirected. For access holds it points
// only to descendants, so siblings outside the denied branch remain visible.
func expandComponent(keys []string, graph map[string][]string, seen map[string]bool) []string {
	for _, key := range keys {
		seen[key] = true
	}
	for i := 0; i < len(keys); i++ {
		for _, next := range graph[keys[i]] {
			if !seen[next] {
				seen[next] = true
				keys = append(keys, next)
			}
		}
	}
	return keys
}

type importSeries struct {
	count            int64
	ready, added     map[string]*candidate
	registry, topics topicRegistry
	pending          map[string]deferredRoute
}

func (p *publicationPlan) newSeries() *importSeries {
	s := &importSeries{ready: map[string]*candidate{}, added: map[string]*candidate{},
		registry: maps.Clone(p.registry), topics: topicRegistry{}, pending: maps.Clone(p.ledger.Deferred)}
	for key, c := range p.current {
		if p.old[key] != nil {
			s.ready[key] = c
			continue
		}
		for _, d := range c.documents {
			s.pending[d.snap.pointer()] = deferredRoute{key, c.page.SchemaId}
		}
	}
	return s
}

func (s *importSeries) stage(p *publicationPlan, keys []string) {
	for _, key := range keys {
		c := p.current[key]
		s.ready[key], s.added[key] = c, c
		id := c.page.TopicId
		s.registry[id], s.topics[id] = p.nextRegistry[id], p.nextRegistry[id]
		for _, d := range c.documents {
			delete(s.pending, d.snap.pointer())
		}
	}
}

func (s *importSeries) cut(p *publicationPlan, last bool) *publicationPlan {
	part := *p
	if !last {
		part.current, part.nextRegistry = s.ready, s.registry
		if part.validateTopics() != nil || part.compileEvidence() != nil {
			return nil
		}
		part.ledger.Deferred = s.pending
		part.issues = slices.DeleteFunc(slices.Clone(p.issues), func(issue *meta.GovernanceIssue) bool {
			return issue.PageKey != "" && s.ready[issue.PageKey] == nil
		})
	}
	// The ledger above covers the entire ready set. Only write new pages.
	// No retirement, pointer cleanup or rewrite of another batch is allowed.
	part.current, part.nextRegistry = s.added, s.topics
	part.old, part.pointers = nil, nil
	part.generation += s.count
	if s.count > 0 {
		part.strategies = nil
	}
	return &part
}
