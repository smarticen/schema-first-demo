package biz

import (
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func (q *searchSet) entity(f *property, label string) (string, error) {
	if key, exact := q.exactSubject(label); exact {
		target := q.entities[key]
		if target == nil || target.schema == nil || target.schema.Id != f.TargetType {
			return "", invalid("关联对象不可用，请核对类型和对象")
		}
		return key, nil
	}
	var target string
	for _, key := range q.aliases[normalized(label)] {
		v := q.entities[key]
		if v == nil || v.schema == nil || v.schema.Id != f.TargetType {
			continue
		}
		if target != "" {
			return "", invalid("对象身份有歧义")
		}
		target = key
	}
	if target == "" {
		return "", invalid("找不到关联对象 " + label)
	}
	return target, nil
}
func (q *searchSet) rawConditions(t *blueprint, meta map[string]string, r indexRow, item *entry) (map[string]string, error) {
	if t == nil {
		// An unclassified document can still be cited as a reference, but
		// has no declared domains with which to establish applicability.
		item.Scopes = nil
		return nil, nil
	}
	s := Snapshot{Attributes: meta}
	fields, err := inputFields(s)
	if err != nil {
		return nil, err
	}
	resolver := scopeResolver{t, q.entity, func(key string) *subjectValues { return q.entities[key] }}
	if err = q.rawLinks(t, fields); err != nil {
		return nil, err
	}
	// The raw chunk is already bound to an immutable source and anchor.
	// Validate the matching tuple here, other anchors during compilation.
	item.Scopes, err = resolver.conditions(s, fields, r.item)
	if err != nil {
		return nil, err
	}
	return fields, q.rawFilters(t, fields, item.Scopes)
}

func (q *searchSet) applicable(t *blueprint, rows []*scope) (*scope, vocabulary.Match) {
	if len(rows) == 0 {
		rows = []*scope{{}}
	}
	shape := dimensions(t)
	var best *scope
	status := vocabulary.Excluded
	for _, row := range rows {
		if row == nil || !q.subjectMatches(shape.owner, row.Subject) {
			continue
		}
		if result := q.matchRow(t, row); result > status {
			best, status = row, result
		}
	}
	return best, status
}

func (q *searchSet) subjectMatches(owner *property, value string) bool {
	if q.req.Subject != "" && !q.sameSubject(q.req.Subject, value) {
		return false
	}
	if owner != nil {
		if value != "" && q.topicKeys != nil {
			v := q.entities[value]
			if v == nil || v.schema == nil || v.schema.Id != owner.TargetType {
				return false
			}
		}
		if want := q.req.Filters[owner.Key]; want != "" && !q.sameSubject(want, value) {
			return false
		}
	}
	return true
}

func (q *searchSet) matchRow(t *blueprint, row *scope) vocabulary.Match {
	shape := dimensions(t)
	if t == nil || !typedScope(shape, row) {
		return vocabulary.Unknown
	}
	if !q.matchesFilters(shape, row) {
		return vocabulary.Excluded
	}
	wanted := q.wanted(shape)
	result := q.ownerCoverage(t, row)
	for k := range shape.axes {
		if row.Values[k] == "" && !slices.Contains(row.Unrestricted, k) {
			result = min(result, vocabulary.Unknown)
		}
	}
	for key, value := range wanted {
		result = min(result, matchDimension(shape, row, key, value))
	}
	for key := range row.Values {
		if wanted[key] == "" {
			result = min(result, vocabulary.Partial)
		}
	}
	if len(row.Unknown) > 0 {
		result = min(result, vocabulary.Unknown)
	}
	return result
}

// Older projections can contain rows written without a typed field or
// without the catalog of an unrestricted dynamic condition. A missing
// catalog must never mean "every possible value".
func typedScope(shape scopeShape, row *scope) bool {
	if row.Subject != "" && shape.owner == nil || !validFlags(shape, row, &scope{}) {
		return false
	}
	for key, value := range row.Values {
		f := shape.axes[key]
		if !typedAxis(row, f) || !criteria.ValidLiteral(f, value) || scopeDomain(row, key).Check(value) != nil {
			return false
		}
	}
	for _, key := range row.Unrestricted {
		if !typedAxis(row, shape.axes[key]) {
			return false
		}
	}
	return true
}

func typedAxis(row *scope, f *property) bool {
	if f == nil || (f.ValueType != "text" && f.ValueType != "date") || !vocabulary.Valid(row.Comparisons[f.Key]) {
		return false
	}
	return f.RefRelationProp == "" || row.Subject != "" && row.Catalogs[f.Key] != "" && len(row.ContextEvidence) != 0
}

// Conditions retain their field IDs even when the current type does not
// declare them. Such a row must never be reported as fully applicable.
func (q *searchSet) wanted(shape scopeShape) map[string]string {
	wanted := map[string]string{}
	for key, value := range q.req.Conditions {
		wanted[key] = value
	}
	for k := range shape.axes {
		if v := q.req.Filters[k]; v != "" {
			wanted[k] = v
		}
	}
	return wanted
}

func (q *searchSet) matchesFilters(shape scopeShape, row *scope) bool {
	for k := range shape.axes {
		if v := q.req.Filters[k]; v != "" && matchDimension(shape, row, k, v) < vocabulary.Partial {
			return false
		}
	}
	return true
}
func matchDimension(shape scopeShape, row *scope, k, value string) vocabulary.Match {
	if !typedAxis(row, shape.axes[k]) || !criteria.ValidLiteral(shape.axes[k], value) {
		return vocabulary.Unknown
	}
	d := scopeDomain(row, k)
	if slices.Contains(row.Unrestricted, k) {
		if strings.TrimSpace(value) == "" || d.Check(value) != nil {
			return vocabulary.Unknown
		}
		return vocabulary.Covered
	}
	result := d.Compare(row.Values[k], value)
	if slices.Contains(row.Unknown, k) {
		return min(result, vocabulary.Unknown)
	}
	return result
}

func (q *searchSet) ownerCoverage(t *blueprint, row *scope) vocabulary.Match {
	owner := dimensions(t).owner
	if owner != nil && row.Subject == "" {
		return vocabulary.Unknown
	}
	if row.Subject != "" && q.req.Subject == "" && (owner == nil || q.req.Filters[owner.Key] == "") {
		return vocabulary.Partial
	}
	return vocabulary.Covered
}

func (q *searchSet) constrained() bool {
	return len(q.req.Conditions) > 0 || len(q.req.Filters) > 0 || q.req.Subject != ""
}

// A display filter selects direct observations. A field catalog can be
// necessary to interpret one, but cannot replace it as the observation.
func (q *searchSet) availableRefs(h *retrieve.SearchHit, main int) map[string]bool {
	available := make(map[string]bool, len(h.CitationIds))
	for i, ref := range h.CitationIds {
		if _, seen := available[ref]; seen {
			continue
		}
		id, cursor, anchor := splitRef(ref)
		key, _, _ := strings.Cut(ref, "#")
		if cursor == "" || anchor == "" || q.latest[id] != cursor || q.sources[key] == nil {
			continue
		}
		available[ref] = i >= main || q.allowed(ref)
	}
	return available
}

func completeGroup(g *retrieve.SearchEvidenceGroup, available map[string]bool, direct []string) bool {
	if g == nil || len(g.Required) == 0 {
		return false
	}
	primary := false
	for _, ref := range g.Required {
		if !available[ref] {
			return false
		}
		primary = primary || slices.Contains(direct, ref)
	}
	return primary
}

// Preserve entire groups or none of them. A surviving independent group
// carries only its own anchors. Removing one shared dependency invalidates
// every group that needed it, even if their excerpts are identical.
func (q *searchSet) checkSupport(row *scored) bool {
	h := row.hit
	if (q.constrained() || q.req.Fact != nil) && h.Coverage != "covered" {
		return false
	}
	available := q.availableRefs(h, row.main)
	h.Support = slices.DeleteFunc(h.Support, func(g *retrieve.SearchEvidenceGroup) bool {
		return !completeGroup(g, available, h.CitationIds[:row.main])
	})
	if len(h.Support) == 0 {
		return false
	}
	used := map[string]bool{}
	for _, g := range h.Support {
		for _, ref := range g.Required {
			used[ref] = true
		}
	}
	primary := 0
	refs := h.CitationIds[:0]
	for i, ref := range h.CitationIds {
		if used[ref] {
			refs = append(refs, ref)
			delete(used, ref)
			if i < row.main {
				primary++
			}
		}
	}
	h.CitationIds, row.main = refs, primary
	// Ordinary retrieval hits are citations. Only the full-space resolver
	// can establish a certain value.
	h.Authoritative = false
	if h.Quality == "verified" {
		h.Quality = "quoted"
	}
	return primary > 0
}
