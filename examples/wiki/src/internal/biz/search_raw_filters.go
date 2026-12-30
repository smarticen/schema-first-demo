package biz

import (
	"context"
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
)

// Display filters are evaluated against current page properties. An original
// has not necessarily passed publication checks, so a matching literal in its
// metadata must first be checked against the same published type and owner.
func (q *searchSet) prepareRawFilters(ctx context.Context) error {
	if len(q.req.Filters) == 0 {
		return nil
	}
	owners := map[string]bool{}
	if q.prepareFilterOwners(owners) {
		checked, err := criteria.New(q.typed)
		if err != nil {
			return invalid(err.Error())
		}
		q.filterCatalog = checked
	}
	if len(owners) > 0 {
		return q.loadSubjects(ctx, owners)
	}
	return nil
}

func (q *searchSet) prepareFilterOwners(owners map[string]bool) bool {
	ordered := false
	for t, f := range q.filterFields {
		if f.Applicability {
			continue
		}
		if f.ValueType == "range" || f.ValueType == "ordered_set" {
			ordered = true
		}
		rel, _, ok := strings.Cut(f.RefRelationProp, ".")
		if owner := propertyByKey(t, rel); ok && owner != nil {
			owners[owner.TargetType] = true
		}
	}
	return ordered
}

func (q *searchSet) rawLinks(t *blueprint, attrs map[string]string) error {
	relations := map[string]*property{}
	if owner := dimensions(t).owner; owner != nil {
		relations[owner.Key] = owner
	}
	for key := range q.req.Filters {
		f := propertyByKey(t, key)
		if f == nil || f.Applicability {
			continue
		}
		switch {
		case f.ValueType == "relation":
			relations[key] = f
		case f.RefRelationProp != "":
			rel, _, _ := strings.Cut(f.RefRelationProp, ".")
			relations[rel] = propertyByKey(t, rel)
		case f.OwnerRelation != "":
			relations[f.OwnerRelation] = propertyByKey(t, f.OwnerRelation)
		}
	}
	for key, owner := range relations {
		names, err := q.rawOwners(owner, attrs[key])
		if err != nil {
			return err
		}
		attrs[key] = names
	}
	return nil
}

func (q *searchSet) rawOwners(f *property, raw string) (string, error) {
	rows := valueRows(raw)
	if f == nil || f.ValueType != "relation" || !f.Multiple && len(rows) > 1 {
		return "", invalid("原稿关联类型或数量不符")
	}
	var names []string
	for _, row := range rows {
		if row.Owner != "" || row.Point != nil {
			return "", invalid("原稿关联只能引用实体")
		}
		key, err := q.entity(f, row.Value)
		if err != nil {
			return "", err
		}
		names = append(names, key)
	}
	slices.Sort(names)
	return packChoices(slices.Compact(names)), nil
}

func (q *searchSet) rawFilters(t *blueprint, fields map[string]string, scopes []*scope) error {
	for key := range q.req.Filters {
		f := propertyByKey(t, key)
		if f == nil {
			return invalid("原稿没有对应的筛选字段")
		}
		if f.Applicability || f.ValueType == "relation" {
			continue
		}
		rows := valueRows(fields[key])
		if !f.Multiple && len(rows) > 1 {
			return invalid("原稿单值字段含多个取值")
		}
		for _, row := range rows {
			if !q.rawChoice(f, row, fields, scopes) {
				return invalid("原稿筛选值不符合已生效的定义")
			}
		}
	}
	return nil
}

func (q *searchSet) rawChoice(f *property, row attributeChoice, fields map[string]string, scopes []*scope) bool {
	if f.ValueType == "ordered_set" || f.ValueType == "range" {
		// A raw chunk carries no attested self topic. Only an explicit
		// relation can establish its owner before publication.
		if f.OwnerRelation == "" || !slices.Contains(choices(fields[f.OwnerRelation]), q.topicKeys[row.Owner]) {
			return false
		}
		return validOrderedFilter(q.filterCatalog, f, row)
	}
	if row.Point != nil || !criteria.ValidLiteral(f, row.Value) {
		return false
	}
	if f.RefRelationProp == "" {
		return row.Owner == ""
	}
	return q.rawDynamic(f, row, fields, scopes)
}

func (q *searchSet) rawDynamic(f *property, row attributeChoice, fields map[string]string, scopes []*scope) bool {
	relation, key, _ := strings.Cut(f.RefRelationProp, ".")
	refs := choices(fields[relation])
	owner := q.topicKeys[row.Owner]
	if row.Owner == "" && len(refs) == 1 {
		owner = refs[0]
	}
	v := q.entities[owner]
	if v == nil || !slices.Contains(refs, owner) || !slices.Contains(choices(v.attributes[key]), row.Value) {
		return false
	}
	anchors := servingTopic{facts: v.facts}.observations(key, row.Value)
	for _, scope := range scopes {
		for _, ref := range anchors {
			scope.ContextEvidence = uniqueAppend(scope.ContextEvidence, ref)
		}
		slices.Sort(scope.ContextEvidence)
	}
	return len(anchors) > 0
}

func validOrderedFilter(cat *criteria.Catalog, f *property, row attributeChoice) bool {
	if cat == nil || row.Point == nil || row.Point.SetId != f.OrderedSetId || cat.CheckMember(row.Owner, row.Point) != nil {
		return false
	}
	label, ok := cat.MemberLabel(row.Owner, row.Point)
	return ok && label == row.Value && (f.ValueType != "range" || cat.Covers(row.Owner, f.Ranges, row.Point))
}
