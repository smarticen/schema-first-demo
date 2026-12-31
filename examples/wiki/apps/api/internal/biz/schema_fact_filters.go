package biz

import (
	"slices"
	"strings"

	"github.com/samber/lo"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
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
	return slices.ContainsFunc(valueRows(t.attrs[f.Key]), func(row attributeChoice) bool {
		if !t.observedChoice(f.Key, row) {
			return false
		}
		if propertyControl(f) == "relation" {
			return q.sameSubject(row.Value, want) && c.visibleReference(f, row.Value)
		}
		return matchesChoices([]attributeChoice{row}, want) && q.supportedChoice(c, id, f, row)
	})
}

// A relation or point and its selected value must occur together on one
// still-current field. Renamed members can keep their original observation
// only along the stable owner, set, branch and member checked on publication.
func (t servingTopic) observedChoice(key string, row attributeChoice) bool {
	return slices.ContainsFunc(t.facts, func(fact *wiki.AttributeFact) bool {
		return fact != nil && fact.Key == key && len(fact.Evidence) > 0 &&
			slices.ContainsFunc(valueRows(fact.Value), func(original attributeChoice) bool {
				return original == row || sameMember(original, row)
			})
	})
}

func (c *factCatalog) visibleReference(f *property, key string) bool {
	_, found := lo.FindKeyBy(c.topics, func(id string, t servingTopic) bool {
		return t.key == key && t.schema == f.TargetType && !c.retired[id]
	})
	return found
}

func (q *searchSet) supportedChoice(c *factCatalog, id string, f *property, row attributeChoice) bool {
	if !validFilterValue(c.Catalog, f, row) {
		return false
	}
	rel, key, dynamic := strings.Cut(f.RefRelationProp, ".")
	if orderedProperty(f) {
		rel = f.OwnerRelation
		if rel == "" {
			return id == row.Owner
		}
	} else if !dynamic {
		return row.Owner == ""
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
	id, _ := lo.FindKeyBy(c.topics, func(id string, t servingTopic) bool { return t.key == key && !c.retired[id] })
	return id
}
