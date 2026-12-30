package biz

import (
	"context"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
	queries "example.com/wiki/internal/queries"
)

// A question belongs to the space. A branch/member belongs to its full owner
// path. The existing retired_keys ledger also covers these namespaces. Tuple
// serialization prevents collisions for IDs containing slashes or commas.
func criteriaIdentities(t *blueprint) [][3]string {
	var identities [][3]string
	add := func(kind string, path ...string) {
		identities = append(identities, [3]string{"@space", kind, string(definitionJSON(path))})
	}
	for _, q := range t.Questions {
		if q != nil {
			add("question", q.Id)
		}
	}
	for _, set := range t.OrderedSets {
		if set == nil {
			continue
		}
		add("ordered_set", set.OwnerId, set.Id)
		for _, b := range set.Branches {
			if b == nil {
				continue
			}
			add("branch", set.OwnerId, set.Id, b.Id)
			for _, m := range b.Members {
				if m != nil {
					add("member", set.OwnerId, set.Id, b.Id, m.Id)
				}
			}
		}
	}
	return identities
}

func (e *evolution) persistRetiredCriteria(ctx context.Context, db gen.Statements, space string) error {
	kept := map[[3]string]bool{}
	for _, t := range e.queued {
		for _, key := range criteriaIdentities(t) {
			kept[key] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(e.published)) {
		for _, key := range criteriaIdentities(e.published[id]) {
			if kept[key] {
				continue
			}
			if err := db.Q(ctx).MarkRetiredKey(ctx, queries.MarkRetiredKeyParams{
				SpaceID:  space,
				SchemaID: key[0],
				Kind:     key[1],
				ItemKey:  key[2],
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// A missing row is never an instruction to archive. A failed read or a
// truncated target must leave the live definition untouched.
func (e *evolution) requireDisposition() error {
	for _, id := range slices.Sorted(maps.Keys(e.published)) {
		r, retiring := e.retired[id]
		if e.queued[id] != nil {
			if retiring {
				return invalid("同一类型不能同时更新与退役")
			}
			continue
		}
		if !retiring || validateRetirement(r) != nil {
			return invalid("类型「" + e.published[id].Title + "」缺少目标定义或明确的退役方式")
		}
		if r.strategy == "merge" && (e.queued[r.target] == nil || e.queued[r.target].Kind != "entity") {
			return invalid("合并目标失效，请重新选择")
		}
	}
	return nil
}
