package biz

import (
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"
)

// A row's owner is a stable topic ID. Relation attributes use the current
// page key. Match the complete pair before intersecting other selections
// that depend on the same relation.
func (q *searchSet) accepts(t *blueprint, id string, fields map[string]string) bool {
	if !matchesKind(q.req.NodeType, t, id) {
		return false
	}
	possible := map[string]map[string]bool{}
	for key, wanted := range q.req.Filters {
		f := propertyByKey(t, key)
		if f == nil {
			return false
		}
		if f.Applicability {
			continue
		}
		if !q.matchesAttribute(f, fields[key], wanted) {
			return false
		}
		rel := filterRelation(f)
		if rel == "" {
			continue
		}
		target, ok := q.filterOwner(t, rel)
		if !ok {
			return false
		}
		current := q.matchingOwners(fields[key], wanted, fields[rel], target)
		if previous := possible[rel]; previous != nil {
			maps.DeleteFunc(current, func(owner string, _ bool) bool { return !previous[owner] })
		}
		if len(current) == 0 {
			return false
		}
		possible[rel] = current
	}
	return true
}

func (q *searchSet) matchesAttribute(f *property, raw, wanted string) bool {
	if propertyControl(f) == "relation" {
		return slices.ContainsFunc(choices(raw), func(v string) bool { return q.sameSubject(v, wanted) })
	}
	return attributeMatches(raw, wanted)
}

func filterRelation(f *property) string {
	if f.RefRelationProp != "" {
		rel, _, _ := strings.Cut(f.RefRelationProp, ".")
		return rel
	}
	return f.OwnerRelation
}

func (q *searchSet) filterOwner(t *blueprint, rel string) (string, bool) {
	target := q.req.Filters[rel]
	owner := dimensions(t).owner
	if q.req.Subject == "" || owner == nil || owner.Key != rel {
		return target, true
	}
	return q.req.Subject, target == "" || q.sameSubject(target, q.req.Subject)
}

func (q *searchSet) matchingOwners(raw, wanted, links, target string) map[string]bool {
	refs := choices(links)
	return lo.FilterSliceToMap(valueRows(raw), func(row attributeChoice) (string, bool, bool) {
		ref := q.rowOwner(row.Owner, refs)
		return ref, true, matchesChoices([]attributeChoice{row}, wanted) && slices.Contains(refs, ref) &&
			(target == "" || q.sameSubject(ref, target))
	})
}

func (q *searchSet) rowOwner(owner string, refs []string) string {
	if owner == "" && len(refs) == 1 {
		return refs[0]
	}
	return q.topicKeys[owner]
}
