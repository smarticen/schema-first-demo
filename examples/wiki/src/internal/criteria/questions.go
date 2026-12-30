package criteria

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"example.com/wiki/gen/wikirules"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Owner membership in an actual topic's links is checked by the caller using
// the same publication transaction. This checks the declared relation path.
func validOwner(key string, fields map[string]*meta.PropertyDef) bool {
	if key == "" {
		return true
	}
	rel := fields[key]
	return rel != nil && wikirules.PropertyControl(rel.ValueType) == "relation" && rel.TargetType != ""
}
func (c *Catalog) addQuestion(b binding) error {
	q := b.question
	if q == nil || invalidID(q.Id) || blank(q.Label) {
		return fmt.Errorf("请填写完整的问题标识和名称")
	}
	if q.Meaning != "" && blank(q.Meaning) {
		return fmt.Errorf("请为「%s」填写完整问句", q.Label)
	}
	if _, exists := c.questions[q.Id]; exists {
		return fmt.Errorf("空间内的问题标识已被使用 %s", q.Label)
	}
	if !validOwner(q.OwnerRelation, b.fields) {
		return fmt.Errorf("问题「%s」的所属对象必须来自有效关联", q.Label)
	}
	if !b.validPrimary() {
		return fmt.Errorf("问题「%s」的主条件与字段或所属清单不符", q.Label)
	}
	if err := b.validAxes(); err != nil {
		return err
	}
	c.questions[q.Id] = b
	return nil
}
func (b binding) validPrimary() bool {
	q := b.question
	f := b.fields[q.PrimaryField]
	switch q.PrimaryKind {
	case "none":
		return q.PrimaryField == "" && q.OrderedSetId == ""
	case "text":
		return f != nil && wikirules.PropertyControl(f.ValueType) == "text" && q.OrderedSetId == "" && b.matchesOwner(f)
	case "member":
		return orderedField(f, q)
	}
	return false
}
func orderedField(f *meta.PropertyDef, q *meta.QuestionDef) bool {
	return f != nil && wikirules.OrderedProperty(f.ValueType) &&
		f.OrderedSetId == q.OrderedSetId && f.OwnerRelation == q.OwnerRelation
}
func (b binding) matchesOwner(f *meta.PropertyDef) bool {
	if f.RefRelationProp == "" {
		return true
	}
	relation, _, ok := strings.Cut(f.RefRelationProp, ".")
	return ok && relation != "" && b.question.OwnerRelation == relation
}
func (b binding) validAxes() error {
	q := b.question
	seen := map[string]bool{q.PrimaryField: true}
	for _, key := range q.AxisIds {
		f := b.fields[key]
		if seen[key] || f == nil || !wikirules.LiteralProperty(f.ValueType) {
			return fmt.Errorf("问题「%s」的附加条件重复、缺失或类型错误", q.Label)
		}
		if !b.matchesOwner(f) {
			return fmt.Errorf("问题「%s」的动态取值必须来自同一个所属关联", q.Label)
		}
		seen[key] = true
	}
	return nil
}

// Normalize accepts one complete row. The exact primary point remains
// unchanged. It returns a sorted copy of the pairs, never a map which could
// silently replace duplicate dimensions. No text is case-folded or split.
func (c *Catalog) Normalize(questionID, ownerID string, point *meta.Point, dimensions []*meta.Dimension) ([]*meta.Dimension, error) {
	b, ok := c.questions[questionID]
	if !ok || blank(ownerID) {
		return nil, fmt.Errorf("问题或所属对象尚未登记")
	}
	if err := c.checkPoint(b, ownerID, point); err != nil {
		return nil, err
	}
	return b.normalizeAxes(dimensions)
}

func (c *Catalog) checkPoint(b binding, owner string, p *meta.Point) error {
	q := b.question
	if p == nil || p.Kind != q.PrimaryKind {
		return fmt.Errorf("主条件缺失或类型不符")
	}
	switch p.Kind {
	case "none":
		if *p != (meta.Point{Kind: "none"}) {
			return fmt.Errorf("无主条件的问题不能附带额外值")
		}
	case "text":
		if *p != (meta.Point{Kind: "text", Text: p.Text}) || !ValidLiteral(b.fields[q.PrimaryField], p.Text) {
			return fmt.Errorf("请提供有效的精确文本条件")
		}
	case "member":
		return c.checkMember(b, owner, p)
	default:
		return fmt.Errorf("未知的主条件类型")
	}
	return nil
}
func (c *Catalog) checkMember(b binding, owner string, p *meta.Point) error {
	if p.SetId != b.question.OrderedSetId || p.Text != "" {
		return fmt.Errorf("有序主条件必须来自指定清单")
	}
	if err := c.CheckMember(owner, p); err != nil {
		return err
	}
	f := b.fields[b.question.PrimaryField]
	if wikirules.PropertyControl(f.ValueType) == "range" && !c.Covers(owner, f.Ranges, p) {
		return fmt.Errorf("该点不在字段定义的区间内")
	}
	return nil
}

// CheckMember verifies an explicitly selected member against its exact
// edition. An absent point or an unknown branch is never interpreted as a
// negative statement about the product.
func (c *Catalog) CheckMember(owner string, p *meta.Point) error {
	if p == nil || p.Kind != "member" || p.Text != "" {
		return fmt.Errorf("请选择清单中的成员")
	}
	b, ok := c.branches[series{scope{owner, p.SetId}, p.BranchId}]
	if !ok || p.Revision != b.definition.Revision {
		return fmt.Errorf("所属对象、分支或清单修订失效")
	}
	if _, ok = b.positions[p.MemberId]; !ok {
		return fmt.Errorf("成员尚未登记")
	}
	return nil
}

// MemberLabel is projection-only. The label is never used to resolve identity.
func (c *Catalog) MemberLabel(owner string, p *meta.Point) (string, bool) {
	if c.CheckMember(owner, p) != nil {
		return "", false
	}
	b := c.branches[series{scope{owner, p.SetId}, p.BranchId}]
	return b.definition.Members[b.positions[p.MemberId]].Label, true
}

func (b binding) normalizeAxes(dims []*meta.Dimension) ([]*meta.Dimension, error) {
	if len(dims) != len(b.question.AxisIds) {
		return nil, fmt.Errorf("附加条件数量不符")
	}
	out := slices.Clone(dims)
	remaining := make(map[string]bool, len(dims))
	for _, id := range b.question.AxisIds {
		remaining[id] = true
	}
	for i, d := range dims {
		if d == nil || !remaining[d.Id] || !ValidLiteral(b.fields[d.Id], d.Value) {
			return nil, fmt.Errorf("附加条件缺失、重复或取值无效")
		}
		delete(remaining, d.Id)
		copy := *d
		out[i] = &copy
	}
	slices.SortFunc(out, func(a, b *meta.Dimension) int { return strings.Compare(a.Id, b.Id) })
	return out, nil
}

// ValidLiteral checks the local value type and any static list. The owner
// must be resolved separately before testing a dynamic list.
func ValidLiteral(field *meta.PropertyDef, value string) bool {
	if field == nil || blank(value) {
		return false
	}
	if wikirules.PropertyControl(field.ValueType) == "date" {
		return ValidDate(value)
	}
	if wikirules.PropertyControl(field.ValueType) != "text" {
		return false
	}
	if field.ValuePolicy == "strict" && field.RefRelationProp == "" {
		return slices.Contains(strings.Split(field.Options, "\n"), value)
	}
	return true
}

// ValidDate requires a positive Gregorian year, unlike time.Parse alone
// which also accepts year zero.
func ValidDate(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Year() > 0
}
