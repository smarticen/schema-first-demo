package biz

import (
	"maps"
	"reflect"
	"slices"

	"github.com/samber/lo"

	"example.com/wiki/app/internal/criteria"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Questions and order lists never authorize a rewrite of unrelated content.
// Every candidate will be checked, including those whose body was reused.
func diffCriteria(change *meta.SchemaChange, old, next *blueprint) {
	if !reflect.DeepEqual(old.Questions, next.Questions) {
		mark(change, "lazy", "问题定义变化，复核所有候选页与已有声明")
		warnQuestionChanges(change, old, next)
	}
	if !reflect.DeepEqual(old.OrderedSets, next.OrderedSets) {
		mark(change, "lazy", "有序清单变化，复核各分支、区间与已有声明")
	}
	for _, field := range changedBindings(old, next) {
		mark(change, "lazy", "复核原范围与目标范围 · "+field.Label)
	}
}

func changedBindings(before, after *blueprint) []*property {
	return lo.Filter(before.Properties, func(f *property, _ int) bool {
		if !orderedProperty(f) {
			return false
		}
		next := propertyByKey(after, f.Key)
		return next == nil || changedBinding(f, next) || ownerType(before, f) != ownerType(after, next)
	})
}

func warnQuestionChanges(change *meta.SchemaChange, before, after *blueprint) {
	kept := lo.KeyBy(lo.Compact(after.Questions), func(q *meta.QuestionDef) string { return q.Id })
	for _, q := range before.Questions {
		if q != nil && kept[q.Id] == nil {
			change.Warnings = append(change.Warnings, "将移除问题「"+q.Label+"」。有效原文仍引用它时，须先处理对应声明，不能用同名问题替代")
		}
	}
}

func changedBinding(a, b *property) bool {
	return a.ValueType != b.ValueType || a.OrderedSetId != b.OrderedSetId ||
		a.OwnerRelation != b.OwnerRelation || !reflect.DeepEqual(a.Ranges, b.Ranges)
}

func (e *evolution) outline(change *meta.SchemaChange, types definitions, pending rangeDependencies) {
	cat, err := e.transition(types, pending.preview(types, change), false)
	if err != nil {
		change.BlockedBy = append(change.BlockedBy, problemMessage(err))
		return
	}
	next := types[change.SchemaId]
	if next == nil {
		return
	}
	change.ReviewRequired = e.requiresReview(change.SchemaId, next)
	if len(pending) > 0 {
		return
	}
	if change.ReviewRequired {
		change.CoverageToken = e.reviewToken(change.SchemaId, types)
		change.ReviewRequired = next.CoverageReview != change.CoverageToken
		if change.ReviewRequired {
			change.Warnings = append(change.Warnings, "范围待复核，确认前保留当前发布。新增成员须另有来源支撑")
		}
	}
	change.CoveredPoints = cat.PreviewPoints(next)
}

func (state evolution) previewExamples(req *meta.PreviewEvolutionRequest, report *meta.SchemaChange) error {
	if req.SamplePoint == nil && req.SampleOwnerId == "" && req.SampleQuestionId == "" && len(req.SampleDimensions) == 0 {
		return nil
	}
	// Use the same authorized snapshot, including the complete pending
	// graph. A tolerant draft preview cannot validate an example.
	state.queued = lo.Assign(state.queued, definitions{req.Proposed.Id: req.Proposed})
	cat, err := criteria.New(state.queued)
	if err != nil {
		return invalid(err.Error())
	}
	if err = state.checkSample(cat, req); err != nil {
		report.BlockedBy = append(report.BlockedBy, problemMessage(err))
	}
	return nil
}

func (e *evolution) checkSample(cat *criteria.Catalog, req *meta.PreviewEvolutionRequest) error {
	ownerType := cat.Schema(req.SampleQuestionId)
	if q, ok := cat.Question(req.SampleQuestionId); ok && q.OwnerRelation != "" {
		ownerType = propertyByKey(e.queued[ownerType], q.OwnerRelation).TargetType
	}
	if target, known := e.targetTopicTypes()[req.SampleOwnerId]; !known || target != ownerType {
		return invalid("示例问题的所属对象未登记或类型不符")
	}
	_, err := cat.Normalize(req.SampleQuestionId, req.SampleOwnerId, req.SamplePoint, req.SampleDimensions)
	return err
}

// Deliberately exclude transport metadata and the review itself. Binding the
// full old and target definitions prevents a source or definition race from
// granting coverage to a different candidate. This is a consistency token,
// not an authorization token. Schema write permission is checked separately.
func (e *evolution) reviewToken(id string, types definitions) string {
	basis := []any{id, e.inputs, semantic(e.published), semantic(types)}
	routes := map[string][2]string{}
	for source, move := range e.retired {
		if e.published[source] != nil && types[source] == nil {
			routes[source] = [2]string{move.strategy, move.target}
		}
	}
	if len(routes) > 0 {
		basis = append(basis, routes)
	}
	return digestJSON(basis)
}
func semantic(types definitions) definitions {
	result := make(definitions, len(types))
	for key, t := range types {
		if t == nil {
			continue
		}
		x := *t
		x.Version, x.Status, x.CoverageReview = 0, 0, ""
		x.CreatedAt, x.UpdatedAt = nil, nil
		result[key] = &x
	}
	return result
}

func hasOrder(t *blueprint) bool {
	return t != nil && (len(t.OrderedSets) > 0 || len(bindings(t)) > 0)
}

// A type-local range or ordered field is rebound to a different namespace
// even when the same local key and endpoint labels are used. A standalone
// list, by contrast, belongs to its stable topic. Moving only the definition
// that stores it neither changes its revision nor calls for human approval.
func (e *evolution) receivesOrder(id string, next *blueprint) bool {
	_, found := lo.FindKeyBy(e.retired, func(source string, move retirement) bool {
		before := e.published[source]
		return move.strategy == "merge" && move.target == id && before != nil &&
			(len(bindings(before)) > 0 || needsReview(before, next))
	})
	return found
}

func (e *evolution) reviewMigration(report *meta.SchemaChange, old, next *blueprint) {
	if next != nil && e.receivesOrder(report.SchemaId, next) {
		if report.Strategy == "unchanged" {
			report.Strategy = "lazy"
		}
		report.Warnings = append(report.Warnings, "合并涉及原类型的有序清单或适用范围，请在目标类型核对承接内容")
	}
	if report.Strategy == "merge" && old != nil && (hasOrder(old) || len(old.Questions) > 0) {
		report.Warnings = append(report.Warnings, "保存合并后，请在目标类型沿用需要保留的问题、清单和条件，再预览影响")
	}
}

func (e *evolution) requiresReview(id string, next *blueprint) bool {
	return next != nil && (e.receivesOrder(id, next) || needsReview(e.published[id], next))
}

func needsReview(before, after *blueprint) bool {
	if before == nil || after == nil {
		return false
	}
	if len(changedBindings(before, after)) != 0 {
		return true
	}
	targets := branches(after)
	_, reordered := lo.FindKeyBy(branches(before), func(id branchKey, old *meta.OrderedBranch) bool {
		return !sameSequence(old, targets[id])
	})
	return reordered
}

// Called after freezing, before any candidate becomes visible.
func (e *evolution) verifyCoverage() error {
	e.bindQuestionMeanings()
	if err := e.requireDisposition(); err != nil {
		return err
	}
	if err := e.validateTransition(e.queued, e.queued, true); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(e.queued)) {
		next := e.queued[id]
		if err := validateDefinition(next); err != nil {
			return err
		}
		if notes := e.ledger.problems(next); len(notes) > 0 {
			return invalid(notes[0])
		}
		if e.requiresReview(id, next) && next.CoverageReview != e.reviewToken(id, e.queued) {
			return invalid("「" + next.Title + "」的覆盖范围待复核，来源或清单变化后需重新确认")
		}
	}
	return nil
}
