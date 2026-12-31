package biz

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/samber/lo"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// Only fields we actually change are journalled. A matching definition at
// the destination belongs to its author and is never removed on rollback.
type inboundMerge struct {
	source, target      *blueprint
	types, changed      definitions
	edits               []inboundEdit
	warnings, conflicts []string
}

func (e *evolution) newInbound(source, target *blueprint) *inboundMerge {
	return &inboundMerge{source: source, target: target, types: maps.Clone(e.queued), changed: definitions{}}
}

func (e *evolution) inboundPlan(source *blueprint, move retirement) *inboundMerge {
	target := e.queued[move.target]
	if move.strategy != "merge" || target == nil || source.Id == target.Id || source.Kind != "entity" || target.Kind != "entity" {
		return nil
	}
	m := e.newInbound(source, target)
	for _, id := range slices.Sorted(maps.Keys(e.queued)) {
		if id != source.Id {
			m.redirect(e, e.queued[id])
		}
	}
	m.carryOrders(e.targetTopicTypes())
	for _, id := range slices.Sorted(maps.Keys(m.changed)) {
		after := m.changed[id]
		if err := validateDefinition(after); err != nil {
			m.conflicts = append(m.conflicts, after.Title+" · "+problemMessage(err))
		}
		m.conflicts = append(m.conflicts, e.ledger.problems(after)...)
		if needsReview(e.published[id], after) {
			m.warnings = append(m.warnings, "合并后请在「"+after.Title+"」复核适用范围，再发布")
		}
	}
	return m
}

// Never mutate a published or queued definition while producing a preview.
// Question text and nested list members are immutable here.
func (m *inboundMerge) edit(id string) *blueprint {
	if m.changed[id] == nil {
		t := *m.types[id]
		t.Properties = slices.Clone(t.Properties)
		t.OrderedSets = slices.Clone(t.OrderedSets)
		t.CoverageReview = ""
		m.changed[id], m.types[id] = &t, &t
	}
	return m.changed[id]
}

func (m *inboundMerge) redirect(e *evolution, t *blueprint) {
	for i, f := range t.Properties {
		if propertyControl(f) != "relation" || f.TargetType != m.source.Id {
			continue
		}
		copy := *f
		copy.TargetType = m.target.Id
		m.edit(t.Id).Properties[i] = &copy
		m.edits = append(m.edits, inboundEdit{ConsumerSchema: t.Id, SlotKind: "relation", SlotID: f.Key})
		m.warnings = append(m.warnings, t.Title+" · "+relationName(f)+" 将从「"+m.source.Title+"」改为「"+m.target.Title+"」")
		for _, other := range t.Properties {
			relation, key, ok := strings.Cut(other.RefRelationProp, ".")
			if ok && relation == f.Key {
				m.copyChoice(e, key, t.Title+" · "+other.Label)
			}
		}
	}
}

func (m *inboundMerge) copyChoice(e *evolution, key, uses string) {
	from := propertyByKey(m.source, key)
	to := m.types[m.target.Id]
	found := propertyByKey(to, key)
	if from == nil || propertyControl(from) != "text" || from.RefRelationProp != "" {
		m.conflicts = append(m.conflicts, uses+" 的候选值缺少可核对的基础属性")
		return
	}
	if !e.canCarryChoice(m.source.Id, to, from, found) {
		m.conflicts = append(m.conflicts, uses+" 引用「"+from.Label+"」，目标有同名异义或已更改的属性，请先核对")
		return
	}
	m.warnings = append(m.warnings, uses+" 将从「"+to.Title+"」的「"+from.Label+"」读取候选值")
	if found != nil {
		return
	}
	dest := m.edit(to.Id)
	dest.Properties = append(dest.Properties, from)
	m.edits = append(m.edits, inboundEdit{ConsumerSchema: to.Id, SlotKind: "property", SlotID: from.Key})
	m.warnings = append(m.warnings, "在「"+to.Title+"」沿用原属性「"+from.Label+"」，仅从原稿取值")
}

func (e *evolution) canCarryChoice(source string, to *blueprint, from, found *property) bool {
	for _, prior := range []*property{found, propertyByKey(e.published[source], from.Key), propertyByKey(e.published[to.Id], from.Key)} {
		if prior != nil && !reflect.DeepEqual(prior, from) {
			return false
		}
	}
	for label, key := range e.propertyLabels(to) {
		if normalized(label) == normalized(from.Label) && key != from.Key {
			return false
		}
	}
	return true
}

type setUse struct{ family, schema string }

// Sets are scoped by owner and collection ID, never by the display name.
// Preserve sets used by a surviving field. Source-local fields still need
// the explicit transfer flow and their own range approval.
func (m *inboundMerge) carryOrders(topics map[string]string) {
	uses := map[setUse]bool{}
	for id, t := range m.types {
		if id == m.source.Id {
			continue
		}
		for _, f := range t.Properties {
			if f.OrderedSetId != "" {
				uses[setUse{f.OrderedSetId, ownerType(t, f)}] = true
			}
		}
	}
	for _, set := range m.source.OrderedSets {
		schema := topics[set.OwnerId]
		if schema == m.source.Id {
			schema = m.target.Id
		}
		m.carryOrder(set, uses[setUse{set.Id, schema}])
	}
}

func ownerType(t *blueprint, f *property) string {
	if f.OwnerRelation == "" {
		return t.Id
	}
	return lo.FromPtr(propertyByKey(t, f.OwnerRelation)).TargetType
}

func scopedSet(t *blueprint, owner, key string) *meta.OrderedSet {
	return lo.FindOrElse(t.OrderedSets, nil, func(set *meta.OrderedSet) bool {
		return set.OwnerId == owner && set.Id == key
	})
}

func (m *inboundMerge) carryOrder(set *meta.OrderedSet, used bool) {
	dest := m.types[m.target.Id]
	if other := scopedSet(dest, set.OwnerId, set.Id); other != nil {
		if !reflect.DeepEqual(other, set) {
			m.conflicts = append(m.conflicts, "目标已有不同的同一份清单「"+set.Label+"」，请核对所属对象、分支与成员")
		}
		return
	}
	if !used {
		return
	}
	t := m.edit(dest.Id)
	t.OrderedSets = append(t.OrderedSets, set)
	m.edits = append(m.edits, inboundEdit{
		ConsumerSchema: dest.Id, SlotKind: "ordered_set", OwnerID: set.OwnerId, SlotID: set.Id,
	})
	m.warnings = append(m.warnings, "在「"+dest.Title+"」沿用清单「"+set.Label+"」，所属对象 "+set.OwnerId+"、分支和成员不变")
}

func (m *inboundMerge) report(e *evolution, change *meta.SchemaChange) {
	change.Warnings = append(change.Warnings, m.warnings...)
	change.BlockedBy = append(change.BlockedBy, m.conflicts...)
	if len(m.edits) == 0 || len(change.BlockedBy) > 0 {
		return
	}
	// Bind both sides. Two different sets of incoming links can normalize
	// to the same destination, but must never accept each other's receipt.
	after := maps.Clone(m.types)
	delete(after, m.source.Id)
	change.CoverageToken = digestJSON([]any{"inbound-v1", m.source.Id, m.target.Id,
		e.reviewToken(m.source.Id, after), semantic(e.queued), e.versions, e.topicTypes})
}
