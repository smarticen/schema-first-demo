package biz

import (
	"slices"

	"github.com/samber/lo"

	appdomain "example.com/wiki/internal/domain"
)

// An applicability relation is a role of the entire type. Comparing
// relations one key at a time misses moving this role between two
// otherwise unchanged fields, including two fields with homonymous targets.
func sameScopeOwner(a, b *property) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Key == b.Key && a.TargetType == b.TargetType
}

func scopeLayoutChanged(before, after *blueprint) bool {
	if before == nil || after == nil {
		return false
	}
	next := dimensions(after)
	return !sameScopeOwner(dimensions(before).owner, next.owner) || len(changedScopeAxes(before, next)) != 0
}

// A missing term is unknown, including when no row was entered. Even
// "unrestricted" was a statement within a named domain, not permission
// to discard that domain. Look in old field order for a stable diagnostic.
func changedScopeAxes(before *blueprint, next scopeShape) []*property {
	return lo.Filter(before.Properties, func(old *property, _ int) bool {
		now := next.axes[old.Key]
		return old.Applicability && propertyControl(old) != "relation" &&
			(now == nil || now.ValueType != old.ValueType || now.RefRelationProp != old.RefRelationProp)
	})
}

func (p *publicationPlan) checkScopeAxes(e scopeEvidence, changes []*property, after scopeShape, prior *appdomain.WikiPage) error {
	for _, old := range changes {
		cells := e.retained(old.Key)
		if after.axes[old.Key] == nil && len(cells) > 0 {
			return invalid("移除「" + old.Label + "」会丢失" + p.visibleTopic(prior) + "的适用条件，空白或不限也不能自动改为无条件适用。请核对并修订原文或适用条件")
		}
		delete(cells, scopeCell{})
		if len(cells) > 0 {
			return invalid("调整「" + old.Label + "」会改变" + p.visibleTopic(prior) + "已声明条件的取值类型或候选来源，请核对并修订原文或适用条件")
		}
	}
	return nil
}

func (p *publicationPlan) previewScopeTarget(id string, target *blueprint) *blueprint {
	if (id == target.Id || p.mergedInto(id, target.Id)) && scopeLayoutChanged(p.schema.published[id], target) {
		return target
	}
	return nil
}

// Check frozen originals before either a fresh extraction or a reuse.
// A new source revision is independently checked against the new type.
func (p *publicationPlan) checkScopeChanges(c *candidate) error {
	for _, doc := range c.documents {
		if err := p.checkScopeLayout(doc.snap, c.schema); err != nil {
			return err
		}
	}
	return nil
}

func (p *publicationPlan) checkScopeLayout(s Snapshot, target *blueprint) error {
	pub := p.pointers[p.scopePointer(s)]
	prior := p.byID[pub.ID]
	if prior == nil || prior.Archived || target == nil || p.schema.published[prior.SchemaId] == nil {
		return nil
	}
	old := p.schema.published[prior.SchemaId]
	before, after := dimensions(old), dimensions(target)
	changes := changedScopeAxes(old, after)
	if sameScopeOwner(before.owner, after.owner) && len(changes) == 0 && (pub.Cursor == s.Cursor || before.owner == nil) {
		return nil
	}
	evidence, err := p.scopeEvidence(s, pub)
	if err != nil {
		return err
	}
	if err = p.checkScopeAxes(evidence, changes, after, prior); err != nil {
		return err
	}
	return p.checkRetainedOwners(evidence, before.owner, after.owner, prior)
}

func (p *publicationPlan) checkRetainedOwners(e scopeEvidence, old, next *property, prior *appdomain.WikiPage) error {
	if old == nil && next == nil {
		return nil
	}
	cells := e.retained("")
	if len(cells) == 0 {
		return nil
	}
	if next == nil {
		return invalid("移除「" + old.Label + "」会丢失" + p.visibleTopic(prior) + "的适用对象要求，请核对并修订原文或适用条件")
	}
	delete(cells, scopeCell{})
	if len(cells) == 0 {
		return nil
	}
	links, err := p.scopeLinks(e.before.source, e.after.source, old, next, prior)
	if err != nil {
		return err
	}
	for cell := range cells {
		if !p.keepsSubject(old, next, cell.value, links) {
			return p.changedSubject(prior, next)
		}
	}
	return nil
}

func (p *publicationPlan) changedSubject(prior *appdomain.WikiPage, next *property) error {
	return invalid("调整后" + p.visibleTopic(prior) + "的「" + next.Label + "」会改变条目的适用对象，请在原稿归类中逐条核对并从目录选择")
}

type scopeLinks struct {
	before, after []string
}

func (p *publicationPlan) scopeLinks(previous, s Snapshot, old, next *property, prior *appdomain.WikiPage) (scopeLinks, error) {
	var links scopeLinks
	fields, err := inputFields(s)
	if err != nil {
		return links, err
	}
	if old != nil {
		links.before = choices(previousSelection(prior, previous, old.Key))
	}
	if fields[next.Key] != "" {
		resolved, err := p.relations(next, fields[next.Key])
		if err != nil {
			return links, err
		}
		links.after = choices(resolved)
	}
	return links, nil
}

func (p *publicationPlan) keepsSubject(old, next *property, label string, links scopeLinks) bool {
	if old == nil {
		return false
	}
	before := p.priorSubject(old, label)
	if before == nil || before.Archived || before.SchemaId != old.TargetType || before.TopicId == "" || !slices.Contains(links.before, before.PageKey) {
		return false
	}
	current, err := p.relationTarget(next, label)
	return err == nil && liveRelation(current, next) &&
		current.page.TopicId == before.TopicId && slices.Contains(links.after, current.page.PageKey)
}
