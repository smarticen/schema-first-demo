package criteria

import (
	"fmt"

	"github.com/samber/lo"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

type extent struct {
	branch     ordered
	start, end int // end is exclusive
}

// Segment endpoints are bound to their exact edition. Unbounded is an
// explicit choice on the current finite list, never a missing field.
func (c *Catalog) segment(owner string, r *meta.OrderedRange) (extent, error) {
	if r == nil || owner != r.OwnerId {
		return extent{}, fmt.Errorf("区间缺失或所属对象不符")
	}
	branch, ok := c.branches[series{owner, r.SetId, r.BranchId}]
	if !ok || branch.definition.Revision != r.Revision {
		return extent{}, fmt.Errorf("区间所属分支或清单修订已变化，请重新选择")
	}
	start, err := branch.bound(r, r.Lower, true)
	if err != nil {
		return extent{}, err
	}
	end, err := branch.bound(r, r.Upper, false)
	if err != nil {
		return extent{}, err
	}
	if end <= start {
		return extent{}, fmt.Errorf("区间倒置或未覆盖任何成员")
	}
	return extent{branch, start, end}, nil
}
func (b ordered) bound(r *meta.OrderedRange, v *meta.RangeBound, lower bool) (int, error) {
	if v == nil {
		return 0, fmt.Errorf("缺少端点，请明确选择边界")
	}
	if v.Mode == "unbounded" {
		if *v != (meta.RangeBound{Mode: "unbounded"}) {
			return 0, fmt.Errorf("无界端点不能同时指定成员")
		}
		if lower {
			return 0, nil
		}
		return len(b.definition.Members), nil
	}
	if v.Mode != "open" && v.Mode != "closed" {
		return 0, fmt.Errorf("请明确选择端点是否包含")
	}
	if !sameEdition(r, v) {
		return 0, fmt.Errorf("两个端点必须来自同一对象、清单、分支和修订")
	}
	i, ok := b.positions[v.MemberId]
	if !ok {
		return 0, fmt.Errorf("区间端点未登记")
	}
	if lower == (v.Mode == "open") {
		i++
	}
	return i, nil
}
func sameEdition(r *meta.OrderedRange, v *meta.RangeBound) bool {
	return r.OwnerId == v.OwnerId && r.SetId == v.SetId && r.BranchId == v.BranchId && r.Revision == v.Revision
}

// Expand rejects an entire union if any single segment is malformed. The
// result is made of full points, so equal labels never merge two branches.
func (c *Catalog) Expand(ownerID string, ranges []*meta.OrderedRange) ([]*meta.Point, error) {
	if len(ranges) == 0 {
		return nil, fmt.Errorf("至少选择一个有依据的区间")
	}
	return c.expand(ownerID, ranges, true)
}

// PreviewPoints reports membership across a validated type. Points lack an
// owner field, so a preview spanning multiple owners must remain empty.
func (c *Catalog) PreviewPoints(t *meta.MetaSchema) []*meta.Point {
	ranges := lo.FlatMap(t.Properties, func(f *meta.PropertyDef, _ int) []*meta.OrderedRange { return f.Ranges })
	if len(ranges) == 0 || ranges[0] == nil {
		return nil
	}
	points, _ := c.expand(ranges[0].OwnerId, ranges, false)
	return points
}

func (c *Catalog) expand(ownerID string, ranges []*meta.OrderedRange, singleSet bool) ([]*meta.Point, error) {
	seen := map[meta.Point]bool{}
	var result []*meta.Point
	for _, r := range ranges {
		interval, err := c.segment(ownerID, r)
		if err != nil {
			return nil, err
		}
		if singleSet && r.SetId != ranges[0].SetId {
			return nil, fmt.Errorf("同一组区间不能跨清单")
		}
		members := interval.branch.definition.Members[interval.start:interval.end]
		for _, member := range members {
			point := meta.Point{Kind: "member", SetId: r.SetId, BranchId: r.BranchId, Revision: r.Revision, MemberId: member.Id}
			if !seen[point] {
				seen[point] = true
				result = append(result, &point)
			}
		}
	}
	return result, nil
}

type Comparison string

const (
	Unknown      Comparison = "unknown"
	Incomparable Comparison = "incomparable"
	Inside       Comparison = "inside"
	Outside      Comparison = "outside"
)

// Compare is about membership only. A valid point outside a range is not a
// statement that a feature is unsupported. A different branch has no order.
func (c *Catalog) Compare(owner string, r *meta.OrderedRange, point *meta.Point) Comparison {
	if c.CheckMember(owner, point) != nil {
		return Unknown
	}
	span, err := c.segment(owner, r)
	if err != nil {
		return Unknown
	}
	if point.SetId != r.SetId || point.BranchId != r.BranchId {
		return Incomparable
	}
	i := span.branch.positions[point.MemberId]
	if i < span.start || i >= span.end {
		return Outside
	}
	return Inside
}

func (c *Catalog) Covers(owner string, ranges []*meta.OrderedRange, p *meta.Point) bool {
	hit := false
	for _, r := range ranges {
		if r == nil {
			return false
		}
		if owner != r.OwnerId {
			continue
		}
		switch c.Compare(owner, r, p) {
		case Unknown:
			return false
		case Inside:
			hit = true
		}
	}
	return hit
}
