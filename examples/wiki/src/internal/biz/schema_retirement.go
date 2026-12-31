package biz

import (
	"maps"
	"slices"

	"github.com/samber/lo"
)

func localIdentities(t *blueprint) [][3]string {
	keys := make([][3]string, 0, len(t.Properties)+len(t.Blocks))
	for _, f := range t.Properties {
		keys = append(keys, [3]string{t.Id, "property", f.Key})
	}
	for _, b := range t.Blocks {
		keys = append(keys, [3]string{t.Id, "section", b.Key})
	}
	return keys
}

func (types definitions) criteriaKeys() [][3]string {
	return lo.FlatMap(slices.Sorted(maps.Keys(types)), func(id string, _ int) [][3]string {
		return criteriaIdentities(types[id])
	})
}

// A question belongs to the space. A branch/member belongs to its full owner
// path. The existing retired_keys ledger also covers these namespaces. Tuple
// serialization prevents collisions for IDs containing slashes or commas.
func criteriaIdentities(t *blueprint) [][3]string {
	var identities [][3]string
	add := func(kind string, path ...string) {
		identities = append(identities, [3]string{"@space", kind, definitionText(path)})
	}
	for _, q := range lo.Compact(t.Questions) {
		add("question", q.Id)
	}
	for _, set := range lo.Compact(t.OrderedSets) {
		add("ordered_set", set.OwnerId, set.Id)
		for _, b := range lo.Compact(set.Branches) {
			add("branch", set.OwnerId, set.Id, b.Id)
			for _, m := range lo.Compact(b.Members) {
				add("member", set.OwnerId, set.Id, b.Id, m.Id)
			}
		}
	}
	return identities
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
