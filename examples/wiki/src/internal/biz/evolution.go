package biz

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

type retirement struct{ strategy, target string }
type evolution struct {
	checkedCatalog    *criteria.Catalog
	inputs            int64
	topicTypes        map[string]string
	published, queued definitions
	retired           map[string]retirement
	versions          map[string]int64
	ledger            schemaHistory
	pages             map[string][]string
}

func (e *evolution) plan() []*meta.SchemaChange {
	e.bindQuestionMeanings()
	all := maps.Clone(e.published)
	maps.Copy(all, e.queued)
	var result []*meta.SchemaChange
	pending := e.queued.pendingRanges()
	for _, id := range slices.Sorted(maps.Keys(all)) {
		change := e.change(id, e.queued[id], e.retired[id])
		if pending[id] != nil {
			mark(change, "lazy", "清单顺序已变化，请核对区间")
		}
		if change.Strategy != "unchanged" {
			e.outline(change, e.queued, pending)
			if target := e.queued[id]; target != nil {
				change.BlockedBy = append(change.BlockedBy, e.ledger.problems(target)...)
			}
			result = append(result, change)
		}
	}
	return result
}

func (e *evolution) change(id string, next *blueprint, retire retirement) *meta.SchemaChange {
	old := e.published[id]
	keys := e.visiblePageKeys(id)
	// A new type has no pages. Unclassified source cards use the empty key.
	if id == "" {
		keys = nil
	}
	report := &meta.SchemaChange{SchemaId: id, TargetVersion: e.versions[id], Strategy: "unchanged", PageCount: int32(min(len(keys), 1<<31-1)), ImpactedPageKeys: keys[:min(len(keys), 100)]}
	switch {
	case next == nil:
		report.Strategy = retire.strategy
		report.TargetId = retire.target
		if old != nil {
			report.Title = old.Title
		}
		if report.Strategy == "" {
			report.Strategy = "unresolved"
			report.BlockedBy = append(report.BlockedBy, "线上类型缺少目标定义或明确的退役方式")
		}
		if report.Strategy == "delete" {
			report.Warnings = append(report.Warnings, "移除该类型的页面，其他页面的链接保留为文字")
		}
	case old == nil && e.ledger.archived[id] != nil:
		report.Title = next.Title
		e.markObsolete(report, retire)
	case old == nil:
		report.Title, report.Strategy = next.Title, "add"
		if next.Backfill {
			report.Warnings = append(report.Warnings, "会检查未分类的历史原稿")
		}
	default:
		report.Title = next.Title
		diffDefinition(report, old, next)
	}
	e.reviewMigration(report, old, next)
	return report
}

func mark(change *meta.SchemaChange, strategy, reason string) {
	rank := map[string]int{"unchanged": 0, "lazy": 1, "migrate": 2, "rebuild": 3}
	if rank[strategy] > rank[change.Strategy] {
		change.Strategy = strategy
	}
	change.Warnings = append(change.Warnings, reason)
}
func diffDefinition(change *meta.SchemaChange, old, next *blueprint) {
	if old.Kind != next.Kind || old.InstancePolicy != next.InstancePolicy || identityChanges(old.InstanceList, next.InstanceList) {
		mark(change, "rebuild", "重新核验页面身份与候选范围")
	} else if old.InstanceList != next.InstanceList {
		mark(change, "lazy", "调整主题候选清单的显示顺序")
	}
	if old.Hint != next.Hint || old.Backfill != next.Backfill {
		mark(change, "lazy", "更新后续归类规则")
	}
	if old.Title != next.Title {
		mark(change, "migrate", "修改显示名称，页面地址不变")
	}
	diffCriteria(change, old, next)
	diffProperties(change, old, next)
	diffSections(change, old, next)
}

func identityChanges(before, after string) bool {
	if before == after {
		return false
	}
	old, oldErr := dictionary(before)
	next, nextErr := dictionary(after)
	return oldErr != nil || nextErr != nil || !maps.Equal(old, next)
}

func diffProperties(change *meta.SchemaChange, old, next *blueprint) {
	for _, p := range old.Properties {
		if propertyByKey(next, p.Key) == nil {
			mark(change, "migrate", "移除属性 "+p.Label)
		}
	}
	for index, p := range next.Properties {
		before := propertyByKey(old, p.Key)
		switch {
		case before == nil && constrainedField(p):
			mark(change, "rebuild", "新增约束 "+p.Label)
		case before == nil:
			mark(change, "lazy", "新增可选属性 "+p.Label)
		case tighter(before, p):
			mark(change, "rebuild", "重新校验 "+p.Label)
		case before.Label != p.Label || old.Properties[min(index, len(old.Properties)-1)].Key != p.Key:
			mark(change, "migrate", "调整属性展示 "+p.Label)
		case !reflect.DeepEqual(before, p):
			mark(change, "lazy", "放宽或调整属性 "+p.Label)
		}
	}
}
func constrainedField(p *property) bool {
	return p.Applicability || p.Required || p.ValueType == "relation" || p.RefRelationProp != "" || p.ValueType == "ordered_set" || p.ValueType == "range"
}
func tighter(before, after *property) bool {
	if before.Applicability != after.Applicability || before.Comparison != after.Comparison || before.ValueType != after.ValueType || before.TargetType != after.TargetType || before.RefRelationProp != after.RefRelationProp {
		return true
	}
	if before.Multiple && !after.Multiple || !before.Required && after.Required {
		return true
	}
	return stricterEnum(before, after)
}

// Reordering exact options or offering an additional value cannot invalidate
// an existing choice. Removing any option must recheck even hidden conflicts.
func stricterEnum(before, after *property) bool {
	if after.ValuePolicy != "strict" {
		return false
	}
	if before.ValuePolicy != "strict" {
		return true
	}
	if before.Options == after.Options {
		return false
	}
	kept := map[string]bool{}
	for _, v := range strings.Split(after.Options, "\n") {
		kept[v] = true
	}
	for _, v := range strings.Split(before.Options, "\n") {
		if !kept[v] {
			return true
		}
	}
	return false
}
func diffSections(change *meta.SchemaChange, old, next *blueprint) {
	blocks := map[string]*section{}
	positions := map[string]int{}
	for i, b := range old.Blocks {
		positions[b.Key] = i + 1
		blocks[b.Key] = b
	}
	for index, b := range next.Blocks {
		previous := blocks[b.Key]
		switch {
		case previous == nil:
			mark(change, "rebuild", "新增板块 "+b.Title)
		case previous.Rule != b.Rule || previous.Instructions != b.Instructions || (b.Required && !previous.Required):
			mark(change, "rebuild", "改变板块形态或要求 "+b.Title)
		case *previous != *b:
			mark(change, "migrate", "调整板块 "+b.Title)
		}
		if prior := positions[b.Key]; prior != 0 && prior != index+1 {
			mark(change, "migrate", fmt.Sprintf("调整板块顺序「%s」 · 第 %d 项移至第 %d 项", b.Title, prior, index+1))
		}
		delete(blocks, b.Key)
	}
	for _, key := range slices.Sorted(maps.Keys(blocks)) {
		mark(change, "migrate", "移除板块 "+blocks[key].Title+"，保留原始证据")
	}
}

// Check the entire proposed target graph, including users of a changed property.
func (e *evolution) preview(next *blueprint, retire retirement) *meta.SchemaChange {
	e.bindQuestionMeanings()
	id := next.Id
	definitions{id: next}.inheritMeanings(e.published)
	types := maps.Clone(e.queued)
	types[id] = next
	if retire.strategy != "" {
		delete(types, id)
		// The proposed disposition is not saved yet. Use the same owner
		// mapping as the frozen plan without changing the pending target.
		proposed := *e
		proposed.retired = map[string]retirement{}
		maps.Copy(proposed.retired, e.retired)
		proposed.retired[id] = retire
		e = &proposed
	}
	if retire.strategy == "" {
		if err := validateDefinition(next); err != nil {
			return &meta.SchemaChange{SchemaId: id, Title: next.Title, Strategy: "unchanged", BlockedBy: []string{problemMessage(err)}}
		}
	}
	change := e.change(id, types[id], retire)
	if change.Title == "" {
		change.Title = next.Title
	}
	e.outline(change, types, types.pendingRanges())
	change.BlockedBy = append(change.BlockedBy, types.dependencyProblems()...)
	if retire.strategy == "" {
		change.BlockedBy = append(change.BlockedBy, e.ledger.problems(next)...)
		if old := e.published[id]; old != nil && old.Kind != next.Kind && len(e.pages[id]) > 0 {
			change.BlockedBy = append(change.BlockedBy, "存在已发布页面，需先将事件与实体逐一映射到新类型")
		}
	}
	e.impact(change, types)
	for _, other := range slices.Sorted(maps.Keys(types)) {
		change.Warnings = append(change.Warnings, affectedDependencies(types[other], id)...)
	}
	e.checkTargets(change, types, next, retire)
	return change
}

func (types definitions) dependencyProblems() []string {
	var issues []string
	names, keys := map[string]bool{}, map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(types)) {
		t := types[id]
		if names[normalized(t.Title)] || keys[normalized(t.SchemaKey)] {
			issues = append(issues, "类型名称或标识重复："+t.Title)
		}
		names[normalized(t.Title)], keys[normalized(t.SchemaKey)] = true, true
		issues = append(issues, types.dependencies(t)...)
	}
	return issues
}
func (types definitions) problems() []string {
	issues := types.dependencyProblems()
	if err := types.checkCriteria(); err != nil {
		issues = append(issues, problemMessage(err))
	}
	return issues
}

func affectedDependencies(item *blueprint, id string) []string {
	var notes []string
	for _, p := range item.Properties {
		if p.TargetType == id && id != "" {
			notes = append(notes, item.Title+" · "+relationName(p))
		}
		relation, _, ok := strings.Cut(p.RefRelationProp, ".")
		if !ok {
			continue
		}
		if ref := propertyByKey(item, relation); ref != nil && ref.TargetType == id {
			notes = append(notes, item.Title+" · "+p.Label+" 的候选值来自关联「"+ref.Label+"」")
		}
	}
	return notes
}

func (e *evolution) checkTargets(change *meta.SchemaChange, types definitions, item *blueprint, retire retirement) {
	if retire.strategy == "merge" {
		target := types[retire.target]
		if target == nil || item.Kind != "entity" || target.Kind != "entity" {
			change.BlockedBy = append(change.BlockedBy, "只能合并到同一空间的其他实体类型")
		}
	}
	for id, old := range e.published {
		if id != item.Id && strings.EqualFold(item.SchemaKey, old.SchemaKey) {
			change.BlockedBy = append(change.BlockedBy, "标识仍属于已发布类型："+old.Title)
		}
	}
	e.checkIncoming(change, item, retire)
}
func (e *evolution) checkIncoming(change *meta.SchemaChange, item *blueprint, retire retirement) {
	for id, r := range e.retired {
		if r.target == item.Id && e.published[id] != nil && (retire.strategy != "" || item.Kind != "entity") {
			change.BlockedBy = append(change.BlockedBy, "该类型是待合并目标："+e.published[id].Title)
		}
	}
}
