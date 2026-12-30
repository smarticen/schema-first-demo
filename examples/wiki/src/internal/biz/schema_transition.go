package biz

import (
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

type branchKey struct{ owner, set, branch string }

func branches(t *blueprint) map[branchKey]*meta.OrderedBranch {
	result := map[branchKey]*meta.OrderedBranch{}
	if t == nil {
		return result
	}
	for _, set := range t.OrderedSets {
		if set == nil {
			continue
		}
		for _, b := range set.Branches {
			if b != nil {
				result[branchKey{set.OwnerId, set.Id, b.Id}] = b
			}
		}
	}
	return result
}

func sameSequence(a, b *meta.OrderedBranch) bool {
	return a != nil && b != nil && slices.EqualFunc(a.Members, b.Members, func(x, y *meta.OrderedMember) bool {
		return x != nil && y != nil && x.Id == y.Id
	})
}

func (e *evolution) validateTransition(types, validation definitions, final bool) error {
	cat, err := criteria.New(validation)
	if err != nil {
		return invalid(err.Error())
	}
	prior := map[branchKey]*meta.OrderedBranch{}
	for _, t := range e.published {
		maps.Copy(prior, branches(t))
		if err := e.questionsRemainStable(t, cat, types); err != nil {
			return err
		}
	}
	if err := checkEditions(prior, types); err != nil {
		return err
	}
	if !final {
		return checkOwners(types, e.targetTopicTypes(), false)
	}
	return nil
}

// Revisions count effective edits, not keystrokes or repeated saves of a
// target. A display-only rename leaves the member ID sequence unchanged.
func checkEditions(prior map[branchKey]*meta.OrderedBranch, types definitions) error {
	for _, id := range slices.Sorted(maps.Keys(types)) {
		for key, branch := range branches(types[id]) {
			expected := int32(1)
			if old := prior[key]; old != nil {
				expected = old.Revision
				if !sameSequence(old, branch) {
					if expected == math.MaxInt32 {
						return invalid("请为该清单新建分支")
					}
					expected++
				}
			}
			if branch.Revision != expected {
				return invalid("分支「" + branch.Label + "」必须按线上顺序修订，请重新预览")
			}
		}
	}
	return nil
}

func (e *evolution) targetTopicTypes() map[string]string {
	if len(e.retired) == 0 {
		return e.topicTypes
	}
	result := maps.Clone(e.topicTypes)
	for topic, id := range result {
		if retired := e.retired[id]; retired.strategy == "merge" {
			result[topic] = retired.target
		}
	}
	return result
}
func (e *evolution) questionsRemainStable(old *blueprint, cat *criteria.Catalog, types definitions) error {
	for _, q := range old.Questions {
		next, kept := cat.Question(q.Id)
		if !kept {
			continue
		}
		t := types[cat.Schema(q.Id)]
		move := e.retired[old.Id]
		if t == nil || old.Id != t.Id && (move.strategy != "merge" || move.target != t.Id) {
			return invalid("问题「" + q.Label + "」不能改用于其他主题类型")
		}
		if !sameQuestion(q, next) || !e.samePaths(old, t, q, types) {
			return invalid("「" + q.Label + "」的含义或条件已变化，请另建问题，原标识不能改用")
		}
	}
	return nil
}

// A label is editable. The proposition behind a stable ID is fixed at
// publication. Legacy clients may omit it, but cannot silently replace it
// by changing the label or by moving the question through a type merge.
func (e *evolution) bindQuestionMeanings() {
	e.published.inheritMeanings(nil)
	e.queued.inheritMeanings(e.published)
}

func (published definitions) meanings() map[string]string {
	prior := map[string]string{}
	for _, t := range published {
		for _, q := range t.Questions {
			if q != nil {
				prior[q.Id] = questionMeaning(q)
			}
		}
	}
	return prior
}

// Resolve unpublished defaults only on a detached question. An empty field
// in the saved target must still follow edits until the first publication.
// Previously published questions always inherit the original meaning,
// including when clients omit it while renaming the display label.
func (published definitions) previewDraft(draft *blueprint) *blueprint {
	if len(draft.Questions) == 0 {
		return draft
	}
	known := published.meanings()
	view := *draft
	view.Questions = slices.Clone(draft.Questions)
	for i, q := range draft.Questions {
		if q == nil || q.Meaning != "" {
			continue
		}
		if original := known[q.Id]; original != "" {
			q.Meaning = original
			continue
		}
		local := *q
		view.Questions[i] = &local
	}
	return &view
}

func (types definitions) inheritMeanings(published definitions) {
	prior := published.meanings()
	for _, t := range types {
		for _, q := range t.Questions {
			if q != nil && q.Meaning == "" {
				q.Meaning = prior[q.Id]
				if q.Meaning == "" {
					q.Meaning = q.Label
				}
			}
		}
	}
}

func questionMeaning(q *meta.QuestionDef) string {
	if q.Meaning != "" {
		return q.Meaning
	}
	return q.Label
}

func sameQuestion(a, b *meta.QuestionDef) bool {
	return a.Id == b.Id && a.Meaning == b.Meaning && a.OwnerRelation == b.OwnerRelation && a.PrimaryKind == b.PrimaryKind &&
		a.PrimaryField == b.PrimaryField && a.OrderedSetId == b.OrderedSetId &&
		slices.Equal(slices.Sorted(slices.Values(a.AxisIds)), slices.Sorted(slices.Values(b.AxisIds)))
}
func (e *evolution) samePaths(old, after *blueprint, q *meta.QuestionDef, types definitions) bool {
	keys := append(slices.Clone(q.AxisIds), q.OwnerRelation, q.PrimaryField)
	for _, id := range keys {
		if id == "" {
			continue
		}
		before, next := propertyByKey(old, id), propertyByKey(after, id)
		if before == nil || next == nil || before.ValueType != next.ValueType ||
			before.RefRelationProp != next.RefRelationProp {
			return false
		}
		if before.TargetType != next.TargetType && (id != q.OwnerRelation || !e.sameOwnerPath(before, next, types)) {
			return false
		}
		if !e.sameDynamicPath(old, after, before, types) {
			return false
		}
	}
	return true
}

// Rebinding the owner field is a type move only when the origin has
// exactly one explicit exit and the destination is still live. Publication
// separately checks the actual topic identity and relation for every use.
func (e *evolution) sameOwnerPath(a, b *property, types definitions) bool {
	move := e.retired[a.TargetType]
	if propertyControl(a) != "relation" || move.strategy != "merge" || move.target != b.TargetType || types[a.TargetType] != nil {
		return false
	}
	old, target := e.published[a.TargetType], types[b.TargetType]
	if old == nil || target == nil || old.Kind != "entity" || target.Kind != "entity" || old.SpaceId != target.SpaceId {
		return false
	}
	expected := *a
	expected.TargetType, expected.Label = b.TargetType, b.Label
	return reflect.DeepEqual(&expected, b)
}
func (e *evolution) sameDynamicPath(old, after *blueprint, f *property, types definitions) bool {
	relation, key, ok := strings.Cut(f.RefRelationProp, ".")
	if !ok {
		return true
	}
	a, b := propertyByKey(old, relation), propertyByKey(after, relation)
	if a == nil || b == nil {
		return false
	}
	if a.TargetType == b.TargetType {
		return true
	}
	before, next := propertyByKey(e.published[a.TargetType], key), propertyByKey(types[b.TargetType], key)
	return before != nil && reflect.DeepEqual(before, next)
}

// At preview time new owner topics can still be waiting for compilation.
// The final check looks up every owner by registry identity, never by title.
func (e *evolution) verifyOwners(topics map[string]string) error {
	return checkOwners(e.queued, topics, true)
}

// Collection identities are owner-scoped. Two owners may use the same local
// collection ID even when their topics have different types.
func checkOwners(types definitions, topics map[string]string, final bool) error {
	owners := map[string]map[string]bool{}
	ids := slices.Sorted(maps.Keys(types))
	for _, id := range ids {
		for _, set := range types[id].OrderedSets {
			schema, known := topics[set.OwnerId]
			if !known && final || known && types[schema] == nil {
				return invalid("清单「" + set.Label + "」的所属对象未登记或类型不符")
			}
			if owners[set.Id] == nil {
				owners[set.Id] = map[string]bool{}
			}
			owners[set.Id][schema] = true
		}
	}
	for _, id := range ids {
		if err := verifySetTargets(types[id], topics, owners); err != nil {
			return err
		}
	}
	return nil
}

func verifySetTargets(t *blueprint, topics map[string]string, owners map[string]map[string]bool) error {
	for _, f := range t.Properties {
		if f.OrderedSetId == "" {
			continue
		}
		target := t.Id
		if f.OwnerRelation != "" {
			rel := propertyByKey(t, f.OwnerRelation)
			if rel == nil {
				return invalid("有序清单的所属关联不存在")
			}
			target = rel.TargetType
		}
		family := owners[f.OrderedSetId]
		if !family[target] && !family[""] {
			return invalid("清单所属对象与属性「" + f.Label + "」的目标类型不符")
		}
		for _, r := range f.Ranges {
			if schema, known := topics[r.OwnerId]; known && schema != target {
				return invalid("区间「" + f.Label + "」的所属对象类型不符")
			}
		}
	}
	return nil
}
