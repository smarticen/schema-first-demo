package biz

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	"github.com/samber/lo"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// A draft may change an order in one type while an already-saved binding in
// another type still points at the previous revision. The dependent binding
// stays intact and unusable until its own editor explicitly reviews it.
// A missing collection/branch, or any invalid interval in the type being
// edited, is always a blocking error. This view is only for validating a save.
type rangeDependencies map[string][]int

func (types definitions) pendingRanges() rangeDependencies {
	lookup := types.branches()
	pending := rangeDependencies{}
	for id, t := range types {
		for i, f := range t.Properties {
			if f != nil && propertyControl(f) == "range" && awaitsRevision(f, lookup) {
				pending[id] = append(pending[id], i)
			}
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
		for _, i := range pending[id] {
			f := copy.Properties[i]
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
	a, b = cmp.Or(a, &blueprint{}), cmp.Or(b, &blueprint{})
	return !reflect.DeepEqual(a.Questions, b.Questions) || !reflect.DeepEqual(a.OrderedSets, b.OrderedSets) || !reflect.DeepEqual(bindings(a), bindings(b))
}

func bindings(item *blueprint) map[string]*property {
	return lo.FilterSliceToMap(lo.Compact(item.Properties), func(f *property) (string, *property, bool) {
		return f.Key, f, orderedProperty(f)
	})
}
