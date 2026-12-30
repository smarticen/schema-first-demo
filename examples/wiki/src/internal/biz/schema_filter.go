package biz

import (
	"maps"
	"slices"
	"strings"
)

// A row's owner is a stable topic ID. Relation attributes use the current
// page key. Match the complete pair before intersecting other selections
// that depend on the same relation.
func (q *searchSet) pairedFilters(t *blueprint, fields map[string]string) bool {
	possible := map[string]map[string]bool{}
	for key, wanted := range q.req.Filters {
		f := propertyByKey(t, key)
		if f == nil || f.Applicability {
			continue
		}
		rel := f.OwnerRelation
		if f.RefRelationProp != "" {
			rel, _, _ = strings.Cut(f.RefRelationProp, ".")
		}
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
	result := map[string]bool{}
	for _, row := range valueRows(raw) {
		if !attributeMatches(packRows([]attributeChoice{row}), wanted) {
			continue
		}
		ref := q.topicKeys[row.Owner]
		if row.Owner == "" && len(refs) == 1 {
			ref = refs[0]
		}
		if !slices.Contains(refs, ref) {
			continue
		}
		if target == "" || q.sameSubject(ref, target) {
			result[ref] = true
		}
	}
	return result
}
