package biz

import (
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	"maps"
	"slices"
)

// Query text ranks references. Extra structured selectors are hard
// constraints. They can neither replace a missing axis nor change an owner.
func (q *searchSet) matchesFact(c *factCatalog, k factKey) bool {
	req := q.req
	topic := c.topics[k.Topic]
	t := c.definitions[topic.schema]
	if !matchesKind(req.NodeType, t, topic.schema) || !q.factOwner(c, k, req.Subject) {
		return false
	}
	literal := c.literalConditions(k)
	for field, want := range req.Conditions {
		if literal[field] != want {
			return false
		}
	}
	return q.factFilters(c, k, literal)
}

// A member is a typed point. A label alone has neither its identity nor
// its order revision. Only literal conditions can match a raw quotation.
func (c *factCatalog) literalConditions(k factKey) map[string]string {
	literal := map[string]string{}
	for _, d := range k.Axes {
		literal[d.Id] = d.Value
	}
	if k.Primary.Kind == "text" {
		def, _ := c.Question(k.Question)
		literal[def.PrimaryField] = k.Primary.Text
	}
	return literal
}

func (q *searchSet) factOwner(c *factCatalog, k factKey, want string) bool {
	owner := c.topics[k.Owner]
	if want == "" || want == k.Owner || want == owner.key {
		return true
	}
	if key, exact := q.exactSubject(want); exact {
		return key != "" && key == owner.key
	}
	if _, registered := c.retired[want]; registered {
		return false
	}
	keys := q.aliases[normalized(want)]
	return len(keys) == 1 && keys[0] == owner.key
}

func (q *searchSet) factFilters(c *factCatalog, k factKey, literal map[string]string) bool {
	def, _ := c.Question(k.Question)
	topic := c.topics[k.Topic]
	t := c.definitions[topic.schema]
	rest := map[string]string{}
	for field, want := range q.req.Filters {
		switch {
		case field == def.OwnerRelation:
			if !q.factOwner(c, k, want) {
				return false
			}
		case field == def.PrimaryField || slices.Contains(def.AxisIds, field):
			if literal[field] != want {
				return false
			}
		default:
			p := propertyByKey(t, field)
			if p == nil || p.Applicability {
				return false
			}
			rest[field] = want
		}
	}
	if len(rest) == 0 {
		return true
	}
	// Preserve existing relation pairing when checking page properties.
	req := *q.req
	req.Filters = rest
	if def.OwnerRelation != "" {
		req.Filters[def.OwnerRelation] = c.topics[k.Owner].key
	}
	query := *q
	query.req = &req
	return query.supportedFactFilters(c, k)
}

// A mixed text/image and exact query must never present another step or
// screenshot as applicable. Only the original anchors of the selected
// complete witness can participate in ranking and hydration.
func (q *searchSet) restrictToDecision(d *retrieve.FactDecision) {
	if d == nil {
		return
	}
	maps.DeleteFunc(q.results, func(_ int64, row *scored) bool {
		if d.Status == "unavailable" {
			return !row.reference
		}
		h := row.hit
		if d.Status != "certain" || h.Coverage != "covered" || isDeclaration(h.Snippet) {
			return true
		}
		for _, ref := range h.CitationIds {
			if !slices.Contains(d.Evidence, ref) {
				return true
			}
		}
		return len(h.CitationIds) == 0
	})
}
