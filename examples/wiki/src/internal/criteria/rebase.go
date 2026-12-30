package criteria

import (
	"fmt"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Rebase requires the caller to have verified the review of this transition.
// The original list, not a previously expanded target, determines support.
func Rebase(before, after *Catalog, owner string, ranges []*meta.OrderedRange) ([]*meta.Point, error) {
	if before == nil || after == nil {
		return nil, fmt.Errorf("缺少原清单或目标清单")
	}
	original, err := before.Expand(owner, ranges)
	if err != nil {
		return nil, err
	}
	return after.RebaseObserved(owner, ranges, original)
}

type edition struct {
	set, branch string
	revision    int32
}

// RebaseObserved takes the immutable full expansion saved with the ORIGINAL
// declaration. It never treats a previously reviewed list as an observation.
// A lost point is a pending mapping, including when it was counterevidence.
func (c *Catalog) RebaseObserved(owner string, ranges []*meta.OrderedRange, observed []*meta.Point) ([]*meta.Point, error) {
	if len(observed) == 0 {
		return nil, fmt.Errorf("原声明缺少可追溯的成员清单")
	}
	targets, epochs, err := c.rebind(owner, ranges)
	if err != nil {
		return nil, err
	}
	covered, err := c.Expand(owner, targets)
	if err != nil {
		return nil, err
	}
	allowed := make(map[meta.Point]bool, len(covered))
	for _, p := range covered {
		allowed[*p] = true
	}
	result := make([]*meta.Point, 0, len(observed))
	for _, p := range observed {
		if p == nil {
			return nil, fmt.Errorf("原声明的成员为空")
		}
		v := epochs[edition{p.SetId, p.BranchId, p.Revision}]
		point := *p
		point.Revision = v
		if !allowed[point] {
			return nil, fmt.Errorf("旧声明的覆盖发生缩减或来源不明，需先核对证据")
		}
		delete(allowed, point)
		result = append(result, &point)
	}
	return result, nil
}
func (c *Catalog) rebind(owner string, ranges []*meta.OrderedRange) ([]*meta.OrderedRange, map[edition]int32, error) {
	out := make([]*meta.OrderedRange, 0, len(ranges))
	versions := map[edition]int32{}
	for _, r := range ranges {
		if r == nil || owner != r.OwnerId || r.Revision < 1 {
			return nil, nil, fmt.Errorf("旧区间的所属对象或修订不符")
		}
		b, ok := c.branches[series{scope{owner, r.SetId}, r.BranchId}]
		if !ok || b.definition.Revision < r.Revision {
			return nil, nil, fmt.Errorf("区间分支已移除或修订过期")
		}
		v := b.definition.Revision
		versions[edition{r.SetId, r.BranchId, r.Revision}] = v
		next := *r
		next.Revision = v
		next.Lower = revise(r, r.Lower, v)
		next.Upper = revise(r, r.Upper, v)
		out = append(out, &next)
	}
	return out, versions, nil
}
func revise(r *meta.OrderedRange, bound *meta.RangeBound, revision int32) *meta.RangeBound {
	if bound == nil || bound.Mode == "unbounded" {
		return bound
	}
	if !sameEdition(r, bound) {
		return nil
	}
	next := *bound
	next.Revision = revision
	return &next
}
