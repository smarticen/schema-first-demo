package biz

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// A document route may be ready while a different route in the same
// observation is not. The revision comes from evidenceSnapshot.Sources.
type deferredRoute struct {
	Page, Schema string
}

type initialImport struct {
	waiting map[string]deferredRoute
	errors  map[string]error
	sources map[string]bool
}

// Never treat an ordinary structure change as a bootstrap. A retry must
// preserve all previous addresses. Its plan gets the same whole-space
// evidence and identity checks as an indivisible publication.
func (p *publicationPlan) isInitialImport() bool {
	if p.inventory == nil || p.inventory.prior == nil {
		return false
	}
	if len(p.old) != 0 || len(p.registry) != 0 {
		return len(p.inventory.prior.Deferred) > 0 && len(p.strategies) == 0
	}
	for id := range p.strategies {
		if p.schema.published[id] != nil || p.schema.queued[id] == nil {
			return false
		}
	}
	return true
}

func (p *publicationPlan) preparePages() {
	if p.isInitialImport() {
		p.starting = &initialImport{map[string]deferredRoute{}, map[string]error{}, map[string]bool{}}
	}
	keys := slices.Sorted(maps.Keys(p.current))
	p.validateStage(keys, p.prepare)
	p.validateStage(keys, p.compose)
	if p.first != nil {
		return
	}
	p.adjudicate()
	p.validateStage(keys, p.finish)
	if p.first == nil && p.starting != nil && len(p.starting.errors) > 0 {
		p.holdDependents()
		p.checkRemainder()
	}
}

// Prepare every member of a large cyclic component before resolving the
// next stage. Never expose any of these working fragments to readers.
const importPageBudget = 128

func (p *publicationPlan) validateStage(keys []string, stage func(*candidate) error) {
	if p.first != nil {
		return
	}
	var invalidKeys []string
	for window := range slices.Chunk(keys, importPageBudget) {
		for _, key := range window {
			c := p.current[key]
			if c == nil {
				continue
			}
			if err := stage(c); err != nil {
				if p.starting == nil || p.old[key] != nil || len(c.documents) == 0 {
					p.reject(c, err)
					continue
				}
				p.starting.errors[key] = err
				invalidKeys = append(invalidKeys, key)
			}
		}
	}
	for _, key := range invalidKeys {
		p.deferPage(key)
	}
}

func (p *publicationPlan) deferPage(key string) {
	c := p.current[key]
	delete(p.current, key)
	delete(p.identity, identity{c.page.SchemaId, c.page.IdentityKey})
	if _, reserved := p.registry[c.page.TopicId]; !reserved {
		delete(p.nextRegistry, c.page.TopicId)
	}
	for _, doc := range c.documents {
		p.starting.waiting[doc.snap.pointer()] = deferredRoute{key, c.page.SchemaId}
		p.starting.sources[doc.snap.ID] = true
		p.issues = append(p.issues, &meta.GovernanceIssue{
			Kind: "pending_import", SchemaId: c.page.SchemaId, SourceId: doc.snap.ID,
			Detail: c.page.Title + " · " + problemMessage(p.starting.errors[key]),
		})
	}
}

// Edges to pages that failed the very last validation step may already
// have been rendered. Close the reverse graph before validating the cut.
func (p *publicationPlan) holdDependents() {
	parents := map[string][]string{}
	for key, c := range p.current {
		for _, e := range pageEdges(c.page, c.schema) {
			parents[e.To] = append(parents[e.To], key)
		}
	}
	queue := slices.Sorted(maps.Keys(p.starting.errors))
	for len(queue) > 0 {
		missing := queue[0]
		queue = queue[1:]
		for _, key := range parents[missing] {
			if p.current[key] == nil {
				continue
			}
			p.starting.errors[key] = invalid("等待关联页面 " + missing)
			p.deferPage(key)
			queue = append(queue, key)
		}
	}
}

func (p *publicationPlan) checkRemainder() {
	for key := range p.old {
		if p.current[key] == nil {
			p.fail("", invalid("首次导入不能移除上批已发布的页面"))
			return
		}
	}
	if len(p.current) <= len(p.old) || len(p.starting.waiting) == 0 {
		for _, id := range slices.Sorted(maps.Keys(p.starting.sources)) {
			p.fail(id, invalid(p.starting.message()))
		}
		if p.first == nil {
			p.fail("", invalid("没有就绪的新页面"))
		}
		return
	}
	p.issues = slices.DeleteFunc(p.issues, func(i *meta.GovernanceIssue) bool {
		return i.PageKey != "" && p.starting.errors[i.PageKey] != nil
	})
	if err := p.validateTopics(); err != nil {
		p.fail("", err)
	}
}

func (b *initialImport) message() string {
	names := slices.Sorted(maps.Keys(b.errors))
	return fmt.Sprintf("首次导入仍有 %d 个页面待处理。%s · %s", len(names), names[0], problemMessage(b.errors[names[0]]))
}

func (p *publicationPlan) reportDeferred(run *Run, failed []string) []string {
	if p.starting == nil || len(p.starting.errors) == 0 {
		return failed
	}
	run.Reason = strings.TrimSpace(run.Reason + " " + p.starting.message())
	for _, id := range slices.Sorted(maps.Keys(p.starting.sources)) {
		failed = uniqueAppend(failed, id)
	}
	return failed
}
