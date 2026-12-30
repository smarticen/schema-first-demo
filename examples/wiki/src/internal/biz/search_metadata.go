package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
)

func (q *searchSet) metadata(ctx context.Context) error {
	types, err := publishedDefinitions(ctx, q.db, q.req.SpaceId)
	if err != nil {
		return err
	}
	q.typed = types
	if !q.namesForFilters() {
		return nil
	}
	return q.loadNames(ctx)
}

// Filters and explicit subjects use a space-wide name lookup so duplicate
// titles across types remain ambiguous. Plain attributes do not need it.
func (q *searchSet) namesForFilters() bool {
	if q.req.Subject != "" {
		return true
	}
	for _, f := range q.filterFields {
		if f.ValueType == "relation" || f.OwnerRelation != "" || f.RefRelationProp != "" {
			return true
		}
	}
	return false
}

func (q *searchSet) filterFields(yield func(*blueprint, *property) bool) {
	for id, t := range q.typed {
		if !matchesKind(q.req.NodeType, t, id) {
			continue
		}
		for key := range q.req.Filters {
			if f := propertyByKey(t, key); f != nil && !yield(t, f) {
				return
			}
		}
	}
}

func (q *searchSet) loadNames(ctx context.Context) error {
	if q.topicKeys != nil {
		return nil
	}
	q.topicKeys = map[string]string{}
	names := entityNames(q.typed)
	if err := each(ctx, q.db, gen.QuerySearchEntities, func(rows *sql.Rows) error {
		var key, id, title, topic string
		if err := rows.Scan(&key, &id, &title, &topic); err != nil {
			return err
		}
		q.entities[key] = &subjectValues{schema: q.typed[id]}
		if topic != "" {
			q.topicKeys[topic] = key
		}
		title = normalized(title)
		// Both page keys and aliases within a single dictionary are
		// unique. Same-title pages must remain visibly ambiguous.
		q.aliases[title] = append(q.aliases[title], key)
		for _, alias := range names[id][title] {
			q.aliases[alias] = append(q.aliases[alias], key)
		}
		return nil
	}, q.req.SpaceId); err != nil {
		return err
	}
	q.redirected = map[string]string{}
	return each(ctx, q.db, gen.QueryRedirects, func(rows *sql.Rows) error {
		var old, current string
		if err := rows.Scan(&old, &current); err != nil {
			return err
		}
		if q.entities[current] != nil {
			q.redirected[old] = current
		}
		return nil
	}, q.req.SpaceId)
}

func (q *searchSet) loadSubjects(ctx context.Context, owners map[string]bool) error {
	if err := q.loadNames(ctx); err != nil || len(owners) == 0 {
		return err
	}
	return each(ctx, q.db, gen.QuerySearchSubjects, func(rows *sql.Rows) error {
		var key, rules, attrs, facts string
		if err := rows.Scan(&key, &rules, &attrs, &facts); err != nil {
			return err
		}
		v := q.entities[key]
		if v == nil {
			return invalid("关联对象不在当前目录")
		}
		if err := json.Unmarshal([]byte(rules), &v.comparisons); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(attrs), &v.attributes); err != nil {
			return err
		}
		return json.Unmarshal([]byte(facts), &v.facts)
	}, q.req.SpaceId, string(definitionJSON(slices.Sorted(maps.Keys(owners)))))
}

// Published Wiki scopes already contain their frozen catalogs. Only raw
// candidates whose own schema declares a subject need a lookup. An empty
// target means resolve names only, with no property or evidence scan.
func (q *searchSet) subjectTypes() map[string]string {
	owners := map[string]string{}
	for id, t := range q.typed {
		if !matchesKind(q.req.NodeType, t, id) {
			continue
		}
		shape := dimensions(t)
		if shape.owner == nil {
			continue
		}
		owners[id] = ""
		for _, axis := range shape.axes {
			if axis.RefRelationProp != "" {
				owners[id] = shape.owner.TargetType
				break
			}
		}
	}
	return owners
}

// Keep SQLite's result reader free of nested queries. Only originals that
// need a subject wait for the shared lookup. Preserve routing order even
// when several schema mappings select the same paragraph.
type scopedOriginal struct {
	row    indexRow
	unit   fragment
	routes []Snapshot
}

type subjectLookups struct {
	types   map[string]string
	owners  map[string]bool
	pending []scopedOriginal
}

func (s *subjectLookups) deferOriginal(r indexRow, unit fragment, routes []Snapshot) bool {
	if len(s.types) == 0 {
		return false
	}
	needed := false
	for _, route := range routes {
		if owner, ok := s.types[route.Attributes["schema_id"]]; ok && route.selected(r.item) {
			needed = true
			if owner != "" {
				s.owners[owner] = true
			}
		}
	}
	if needed {
		// The parsed entry and routes are sufficient. Do not retain the
		// corresponding JSON payload for every matching paragraph.
		r.payload, r.sourceAttrs = "", ""
		s.pending = append(s.pending, scopedOriginal{r, unit, routes})
	}
	return needed
}

// Invert each published dictionary once per request, not once per page.
func entityNames(types definitions) map[string]map[string][]string {
	out := map[string]map[string][]string{}
	for id, t := range types {
		if t.InstanceList == "" {
			continue
		}
		names := map[string][]string{}
		dict, _ := dictionary(t.InstanceList)
		for alias, canonical := range dict {
			key := normalized(canonical)
			if alias != key {
				names[key] = append(names[key], alias)
			}
		}
		out[id] = names
	}
	return out
}
