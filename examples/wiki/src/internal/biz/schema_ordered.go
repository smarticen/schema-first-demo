package biz

import (
	"encoding/json"
	"reflect"
	"slices"

	"example.com/wiki/app/internal/criteria"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

func (e *evolution) frozenCatalog() (*criteria.Catalog, error) {
	if e.checkedCatalog == nil {
		cat, err := criteria.New(e.queued)
		if err != nil {
			return nil, invalid(err.Error())
		}
		e.checkedCatalog = cat
	}
	return e.checkedCatalog, nil
}

func (p *publicationPlan) checkOrdered(c *candidate, f *property, row *attributeChoice) error {
	if row.Point == nil || row.Point.SetId != f.OrderedSetId || !p.actualOwner(c, f, row.Owner) {
		return invalid("请核对「" + f.Label + "」的所属对象和有序清单")
	}
	cat, err := p.schema.frozenCatalog()
	if err != nil {
		return err
	}
	c = p.observationSource(c)
	if err = cat.CheckMember(row.Owner, row.Point); err != nil {
		if !c.carryMember(cat, f, *row) {
			return invalid("「" + f.Label + "」" + err.Error())
		}
	}
	label, _ := cat.MemberLabel(row.Owner, row.Point)
	if label != row.Value {
		if c.previous == nil || !c.sameObservation(f.Key) {
			return invalid("请核对「" + f.Label + "」成员的名称与标识")
		}
		row.Value = label
	}
	if propertyControl(f) == "range" && !cat.Covers(row.Owner, f.Ranges, row.Point) {
		return invalid("成员未落在「" + f.Label + "」声明的区间内")
	}
	return nil
}

// During an explicit type merge the new page has a different address.
// Reuse only evidence from the original page of the same stable topic.
// The candidate's real previous page still governs publication writes.
func (p *publicationPlan) observationSource(c *candidate) *candidate {
	if c.previous != nil || c.page.TopicId == "" {
		return c
	}
	for _, doc := range c.documents {
		old := p.byID[doc.previous.ID]
		if old != nil && old.TopicId == c.page.TopicId && p.mergedInto(old.SchemaId, c.page.SchemaId) {
			matched := *c
			matched.previous = old
			return &matched
		}
	}
	return c
}

func (p *publicationPlan) actualOwner(c *candidate, f *property, id string) bool {
	if id == "" {
		return false
	}
	if f.OwnerRelation == "" {
		return c.page.TopicId == id
	}
	for _, key := range choices(c.page.Attributes[f.OwnerRelation]) {
		target := p.current[key]
		if target != nil && !target.page.Archived && target.page.TopicId == id {
			return true
		}
	}
	return false
}

// A previously bound SINGLE member may follow its stable ID into the next
// edition after verifyCoverage. This changes only the display projection;
// source rows, joint evidence, and the originally asserted revision stay put.
func (c *candidate) carryMember(cat *criteria.Catalog, f *property, row attributeChoice) bool {
	if c.previous == nil || !c.sameObservation(f.Key) {
		return false
	}
	set, ok := cat.OwnedSet(row.Owner, f.OrderedSetId)
	if !ok {
		return false
	}
	for _, prior := range valueRows(c.previous.Attributes[f.Key]) {
		if !sameMember(row, prior) {
			continue
		}
		for _, branch := range set.Branches {
			if branch.Id != prior.Point.BranchId || branch.Revision < prior.Point.Revision {
				continue
			}
			point := *row.Point
			point.Revision = branch.Revision
			if cat.CheckMember(row.Owner, &point) == nil {
				row.Point.Revision = point.Revision
				return true
			}
		}
	}
	return false
}
func sameMember(x, y attributeChoice) bool {
	if x.Owner != y.Owner || y.Point == nil || x.Point == nil || x.Point.Revision < 1 || x.Point.Revision > y.Point.Revision {
		return false
	}
	p := *x.Point
	p.Revision = y.Point.Revision
	return p == *y.Point
}

func (c *candidate) sameObservation(key string) bool {
	var old []*wiki.AttributeFact
	if json.Unmarshal(c.previous.AttributeFacts, &old) != nil {
		return false
	}
	other := func(f *wiki.AttributeFact) bool { return f == nil || f.Key != key }
	prior := slices.DeleteFunc(old, other)
	next := slices.DeleteFunc(slices.Clone(c.facts), other)
	return len(prior) > 0 && reflect.DeepEqual(prior, next)
}
