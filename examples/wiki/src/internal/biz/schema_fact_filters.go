package biz

import (
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
)

// Extra display filters do not identify a fact. After normalization and the
// whole-space decision they may only narrow delivery. An old display value
// whose original observation disappeared cannot pass that final constraint.
func (q *searchSet) supportedFactFilters(c *factCatalog, k factKey) bool {
	def, _ := c.Question(k.Question)
	topic := c.topics[k.Topic]
	t := c.definitions[topic.schema]
	if !q.accepts(t, topic.schema, topic.attrs) {
		return false
	}
	for name, want := range q.req.Filters {
		if name == def.OwnerRelation {
			continue
		} // Bound by normalization and the selected fact's dependency group.
		f := propertyByKey(t, name)
		if f == nil || !q.supportedField(c, k.Topic, f, want) {
			return false
		}
	}
	return true
}

func (q *searchSet) supportedField(c *factCatalog, id string, f *property, want string) bool {
	t := c.topics[id]
	for _, row := range valueRows(t.attrs[f.Key]) {
		if !t.observedChoice(f.Key, row) {
			continue
		}
		if f.ValueType == "relation" {
			if q.sameSubject(row.Value, want) && c.visibleReference(f, row.Value) {
				return true
			}
			continue
		}
		if !attributeMatches(packRows([]attributeChoice{row}), want) {
			continue
		}
		if q.supportedChoice(c, id, f, row) {
			return true
		}
	}
	return false
}

// A relation or point and its selected value must occur together on one
// still-current field. Renamed members can keep their original observation
// only along the stable owner, set, branch and member checked on publication.
func (t servingTopic) observedChoice(key string, row attributeChoice) bool {
	for _, fact := range t.facts {
		if fact == nil || fact.Key != key || len(fact.Evidence) == 0 {
			continue
		}
		for _, original := range valueRows(fact.Value) {
			if original == row || sameMember(original, row) {
				return true
			}
		}
	}
	return false
}

func (c *factCatalog) visibleReference(f *property, key string) bool {
	for id, t := range c.topics {
		if t.key == key && t.schema == f.TargetType && !c.retired[id] {
			return true
		}
	}
	return false
}

func (q *searchSet) supportedChoice(c *factCatalog, id string, f *property, row attributeChoice) bool {
	rel, key, dynamic := strings.Cut(f.RefRelationProp, ".")
	if f.ValueType == "ordered_set" || f.ValueType == "range" {
		if !validOrderedFilter(c.Catalog, f, row) {
			return false
		}
		if f.OwnerRelation == "" {
			return id == row.Owner
		}
		rel = f.OwnerRelation
	} else {
		if row.Point != nil || !criteria.ValidLiteral(f, row.Value) {
			return false
		}
		if !dynamic {
			return row.Owner == ""
		}
	}
	t := c.topics[id]
	owner, ok := q.filterSubject(c, t, rel, row.Owner)
	if !ok {
		return false
	}
	return !dynamic || slices.Contains(choices(owner.attrs[key]), row.Value) && len(owner.observations(key, row.Value)) > 0
}

func (q *searchSet) filterSubject(c *factCatalog, t servingTopic, rel, requested string) (servingTopic, bool) {
	f := propertyByKey(c.definitions[t.schema], rel)
	links := choices(t.attrs[rel])
	if f == nil || requested == "" && len(links) != 1 {
		return servingTopic{}, false
	}
	if requested == "" {
		requested = c.topicAtKey(links[0])
	}
	target, ok := c.topics[requested]
	if !ok || c.retired[requested] || target.schema != f.TargetType {
		return servingTopic{}, false
	}
	want := q.req.Filters[rel]
	if want != "" && !q.sameSubject(target.key, want) {
		return servingTopic{}, false
	}
	return target, slices.Contains(links, target.key) && len(t.observations(rel, target.key)) > 0
}

func (c *factCatalog) topicAtKey(key string) string {
	for id, t := range c.topics {
		if t.key == key && !c.retired[id] {
			return id
		}
	}
	return ""
}
