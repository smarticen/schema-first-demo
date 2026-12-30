package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// This is indexed once per preview. Only the old graph tells us which
// consumers must keep the same object after two namespaces are combined.
type mergeEvidence struct {
	consumers map[string][]*property
	choices   map[string]map[string]*property
}

func (p *publicationPlan) incomingEvidence(target string) mergeEvidence {
	input := mergeEvidence{map[string][]*property{}, map[string]map[string]*property{}}
	for id, before := range p.schema.published {
		after := p.schema.queued[id]
		if after == nil {
			continue
		}
		for _, rel := range before.Properties {
			if propertyControl(rel) != "relation" || !p.checksIdentity(rel.TargetType, target) {
				continue
			}
			next := propertyByKey(after, rel.Key)
			if next == nil || next.TargetType != target {
				continue
			}
			input.consumers[id] = append(input.consumers[id], next)
			input.addChoices(p.schema.queued[target], after, rel)
		}
	}
	return input
}

func (m mergeEvidence) addChoices(target, user *blueprint, rel *property) {
	if m.choices[rel.TargetType] == nil {
		m.choices[rel.TargetType] = map[string]*property{}
	}
	for _, f := range user.Properties {
		key, found := strings.CutPrefix(f.RefRelationProp, rel.Key+".")
		if found {
			m.choices[rel.TargetType][key] = propertyByKey(target, key)
		}
	}
}

func (work *Workspace) previewIncoming(ctx context.Context, p *publicationPlan, target *blueprint, consumers map[string][]*property) error {
	for _, key := range slices.Sorted(maps.Keys(p.old)) {
		page := p.old[key]
		fields := consumers[page.SchemaId]
		next := p.previewScopeTarget(page.SchemaId, target)
		if page.Archived || len(fields) == 0 && next == nil {
			continue
		}
		if err := work.previewLinks(ctx, p, page, fields, next); err != nil {
			return err
		}
	}
	return nil
}

func (work *Workspace) previewLinks(ctx context.Context, p *publicationPlan, page *gen.WikiPage, fields []*property, next *blueprint) error {
	matched, err := work.visitMergeInputs(ctx, p, page, func(doc inputDocument) error {
		if err := work.previewScopeLayout(ctx, p, doc.snap, next); err != nil {
			return err
		}
		return p.verifyIncomingLinks(doc.snap, fields)
	})
	if err != nil {
		return err
	}
	if next != nil && !matched {
		return invalid(unresolvedPreview)
	}
	return nil
}

func (p *publicationPlan) verifyIncomingLinks(s Snapshot, fields []*property) error {
	attrs, err := inputFields(s)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if raw, ok := attrs[f.Key]; ok {
			if _, err = p.resolveRelation(s, f, raw); err != nil {
				return err
			}
		}
	}
	return nil
}

// Re-run exactly the same check in the final rebuild. An unchanged source
// can still resolve differently if a newly registered business identity now
// shadows its previous title. Compare stable topic IDs, not titles or URLs.
func (p *publicationPlan) resolveRelation(s Snapshot, f *property, raw string) (string, error) {
	value, err := p.relations(f, raw)
	if err != nil {
		return "", err
	}
	pub := p.pointers[s.pointer()]
	prior := p.byID[pub.ID]
	if prior == nil || pub.Cursor != s.Cursor {
		return value, nil
	}
	old := propertyByKey(p.schema.published[prior.SchemaId], f.Key)
	if old == nil || propertyControl(old) != "relation" || old.TargetType != f.TargetType && !p.mergedInto(old.TargetType, f.TargetType) {
		return value, nil
	}
	before := previousSelection(prior, s, f.Key)
	if before == "" || !p.sameSelection(before, value) {
		return "", invalid("调整后" + p.visibleTopic(prior) + "的「" + f.Label + "」将指向不同的主题，请先在原稿中明确关联对象")
	}
	if old.Applicability && f.Applicability {
		return value, p.checkScopeOwners(s, old, f, prior)
	}
	return value, nil
}

func previousSelection(page *gen.WikiPage, s Snapshot, key string) string {
	var facts []*wiki.AttributeFact
	if json.Unmarshal(page.AttributeFacts, &facts) != nil {
		return ""
	}
	for _, fact := range facts {
		if fact != nil && fact.Key == key && slices.Contains(fact.Evidence, fieldReference(s, key, nil)) {
			return fact.Value
		}
	}
	return ""
}

func (p *publicationPlan) sameSelection(before, after string) bool {
	ids := map[string]bool{}
	for _, ref := range choices(before) {
		old := p.old[ref]
		if old == nil || old.TopicId == "" || old.Archived {
			return false
		}
		ids[old.TopicId] = true
	}
	if len(ids) == 0 {
		return false
	}
	for _, ref := range choices(after) {
		current := p.current[ref]
		if current == nil || !ids[current.page.TopicId] {
			return false
		}
		delete(ids, current.page.TopicId)
	}
	return len(ids) == 0
}

// Verify against the actual evidence gathered from every route of the old
// page. A copied label must never silently lose or create a dynamic choice.
func verifyMergeChoices(page *gen.WikiPage, attrs map[string]string, fields map[string]*property) error {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		f := fields[key]
		if f == nil || mergeChoices("", page.Attributes[key]) != mergeChoices("", attrs[key]) {
			return invalid("「" + page.Title + "」的候选属性无法从原稿原样读取，请先核对属性名和取值")
		}
	}
	return nil
}

func includeMergeFields(attrs, values map[string]string) {
	for key, raw := range values {
		attrs[key] = mergeChoices(attrs[key], raw)
	}
}
