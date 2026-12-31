package biz

import (
	"slices"
	"strings"

	"github.com/samber/lo"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func (q *searchSet) entity(f *property, label string) (string, error) {
	if key, exact := q.exactSubject(label); exact {
		if !q.entities[key].belongsTo(f) {
			return "", invalid("关联对象不可用，请核对类型和对象")
		}
		return key, nil
	}
	var target string
	for _, key := range q.aliases[normalized(label)] {
		if !q.entities[key].belongsTo(f) {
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
	item.Scopes, err = resolver.conditions(s, fields, r.Item)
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
	if owner == nil {
		return true
	}
	if value != "" && q.topicKeys != nil && !q.entities[value].belongsTo(owner) {
		return false
	}
	want := q.req.Filters[owner.Key]
	return want == "" || q.sameSubject(want, value)
}

func (q *searchSet) matchRow(t *blueprint, row *scope) vocabulary.Match {
	shape := dimensions(t)
	if t == nil || !typedScope(shape, row) {
		return vocabulary.Unknown
	}
	filters := q.axisFilters(shape)
	if !filters.match(shape, row) {
		return vocabulary.Excluded
	}
	// Requested conditions keep their field IDs even when absent on this type.
	wanted := lo.Assign(q.req.Conditions, filters)
	result := q.ownerCoverage(shape.owner, row)
	// Typed rows partition the known axes into values, unrestricted and
	// unknown or omitted keys. Neither of the latter establishes coverage.
	if len(row.Values)+len(row.Unrestricted) < len(shape.axes) {
		result = min(result, vocabulary.Unknown)
	}
	for key, value := range wanted {
		result = min(result, matchDimension(shape, row, key, value))
	}
	for key := range row.Values {
		if wanted[key] == "" {
			result = min(result, vocabulary.Partial)
		}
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
	return lo.EveryBy(boundAxes(row), func(key string) bool {
		f := shape.axes[key]
		value, explicit := row.Values[key]
		return typedAxis(row, f) && (!explicit || criteria.ValidLiteral(f, value) && scopeDomain(row, key).Check(value) == nil)
	})
}

func typedAxis(row *scope, f *property) bool {
	if f == nil || !literalProperty(f) || !vocabulary.Valid(row.Comparisons[f.Key]) {
		return false
	}
	return f.RefRelationProp == "" || row.Subject != "" && row.Catalogs[f.Key] != "" && len(row.ContextEvidence) != 0
}

// Only nonempty filters on actual applicability axes restrict a tuple.
// Directory entries and search hits use the same selection.
type axisFilters map[string]string

func (q *searchSet) axisFilters(shape scopeShape) axisFilters {
	return lo.PickBy(q.req.Filters, func(key, value string) bool {
		return value != "" && lo.HasKey(shape.axes, key)
	})
}

func (filters axisFilters) match(shape scopeShape, row *scope) bool {
	for key, value := range filters {
		if matchDimension(shape, row, key, value) < vocabulary.Partial {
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
		if d.Check(value) != nil {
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

func (q *searchSet) ownerCoverage(owner *property, row *scope) vocabulary.Match {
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
	return g != nil && lo.Some(g.Required, direct) &&
		lo.EveryBy(g.Required, func(ref string) bool { return available[ref] })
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
	used := lo.FlatMap(h.Support, func(g *retrieve.SearchEvidenceGroup, _ int) []string { return g.Required })
	direct := h.CitationIds[:row.main]
	// Intersect keeps first occurrence order. A repeated dependency cannot
	// promote a supporting citation into the primary prefix.
	h.CitationIds = lo.Intersect(h.CitationIds, used)
	row.main = len(lo.Intersect(direct, used))
	// Ordinary retrieval hits are citations. Only the full-space resolver
	// can establish a certain value.
	h.Authoritative = false
	if h.Quality == "verified" {
		h.Quality = "quoted"
	}
	return row.main > 0
}
