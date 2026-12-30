package biz

import (
	"maps"
	"reflect"
	"slices"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// A draft may change an order in one type while an already-saved binding in
// another type still points at the previous revision. The dependent binding
// stays intact and unusable until its own editor explicitly reviews it.
// A missing collection/branch, or any invalid interval in the type being
// edited, is always a blocking error. This view is only for validating a save.
type rangeDependencies map[string]map[string]bool

func (types definitions) pendingRanges() rangeDependencies {
	lookup := make(map[branchKey]*meta.OrderedBranch)
	for _, t := range types {
		maps.Copy(lookup, branches(t))
	}
	pending := rangeDependencies{}
	for id, t := range types {
		for _, f := range t.Properties {
			if f == nil || f.ValueType != "range" || !awaitsRevision(f, lookup) {
				continue
			}
			if pending[id] == nil {
				pending[id] = map[string]bool{}
			}
			pending[id][f.Key] = true
		}
	}
	return pending
}

func awaitsRevision(f *property, all map[branchKey]*meta.OrderedBranch) bool {
	stale := false
	for _, r := range f.Ranges {
		if r == nil || r.SetId != f.OrderedSetId {
			return false
		}
		branch := all[branchKey{r.OwnerId, r.SetId, r.BranchId}]
		if branch == nil {
			return false
		}
		stale = stale || branch.Revision != r.Revision
	}
	return stale
}

func (pending rangeDependencies) preview(types definitions, change *meta.SchemaChange) definitions {
	if len(pending) == 0 {
		return types
	}
	view := maps.Clone(types)
	for _, id := range slices.Sorted(maps.Keys(pending)) {
		if id == change.SchemaId {
			continue
		}
		copy := *types[id]
		copy.Properties = slices.Clone(copy.Properties)
		for i, f := range copy.Properties {
			if !pending[id][f.Key] {
				continue
			}
			change.Warnings = append(change.Warnings, "「"+copy.Title+"」中的「"+f.Label+"」仍引用旧顺序。请先保存，再到该类型核对区间，全部确认后方可刷新")
			check := *f
			check.ValueType, check.Ranges = "ordered_set", nil
			copy.Properties[i] = &check
		}
		view[id] = &copy
	}
	return view
}

// The proof's conservative verification set for a changed question,
// ordered list or range binding is all candidates. This grants no authority
// to rewrite otherwise unchanged page bodies.
func criteriaChanged(a, b *blueprint) bool {
	if a == nil {
		a = &blueprint{}
	}
	if b == nil {
		b = &blueprint{}
	}
	return !reflect.DeepEqual(a.Questions, b.Questions) || !reflect.DeepEqual(a.OrderedSets, b.OrderedSets) || !reflect.DeepEqual(bindings(a), bindings(b))
}

func bindings(item *blueprint) map[string]*property {
	result := map[string]*property{}
	for _, f := range item.Properties {
		if f != nil && (f.ValueType == "range" || f.ValueType == "ordered_set") {
			result[f.Key] = f
		}
	}
	return result
}
