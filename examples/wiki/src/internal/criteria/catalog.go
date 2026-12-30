// Package criteria resolves complete, explicitly typed questions using a
// frozen space schema. It does not infer conditions from a page or search hit.
package criteria

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"example.com/wiki/gen/wikirules"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

type scope struct{ owner, set string }
type series struct {
	scope
	branch string
}
type ordered struct {
	definition *meta.OrderedBranch
	// Positions in the supplied list are the only ordering used here.
	positions map[string]int
}
type binding struct {
	question *meta.QuestionDef
	schema   *meta.MetaSchema
	fields   map[string]*meta.PropertyDef
}

// Catalog indexes the caller's immutable snapshot. Never reuse it across
// saves, even if the two targets happen to share a version number.
type Catalog struct {
	questions map[string]binding
	sets      map[scope]*meta.OrderedSet
	branches  map[series]ordered
}

// New checks all definitions together. A source may quote a question defined
// on a different page type, but may not register a second definition for it.
func New(types map[string]*meta.MetaSchema) (*Catalog, error) {
	c := &Catalog{
		questions: map[string]binding{},
		sets:      map[scope]*meta.OrderedSet{},
		branches:  map[series]ordered{},
	}
	ids := slices.Sorted(maps.Keys(types))
	var space string
	for i, id := range ids {
		t := types[id]
		if t == nil || t.Id != id || i > 0 && t.SpaceId != space {
			return nil, fmt.Errorf("清单与问题必须属于同一空间")
		}
		space = t.SpaceId
		for _, set := range t.OrderedSets {
			if err := c.addSet(set); err != nil {
				return nil, err
			}
		}
	}
	for _, id := range ids {
		if err := c.addType(types[id]); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }
func invalidID(s string) bool {
	return blank(s) || strings.TrimSpace(s) != s || utf8.RuneCountInString(s) > 96
}

func (c *Catalog) addSet(set *meta.OrderedSet) error {
	if set == nil || invalidID(set.Id) || blank(set.Label) || invalidID(set.OwnerId) || len(set.Branches) == 0 {
		return fmt.Errorf("有序清单必须有名称、所属对象和至少一个分支")
	}
	key := scope{set.OwnerId, set.Id}
	if c.sets[key] != nil {
		return fmt.Errorf("同一对象的清单标识重复 %s", set.Label)
	}
	c.sets[key] = set
	names := make(map[string]bool, len(set.Branches))
	for _, branch := range set.Branches {
		if err := c.addBranch(key, branch, names); err != nil {
			return err
		}
	}
	return nil
}

func (c *Catalog) addBranch(key scope, b *meta.OrderedBranch, names map[string]bool) error {
	if b == nil || invalidID(b.Id) || blank(b.Label) || b.Revision < 1 || len(b.Members) == 0 {
		return fmt.Errorf("分支必须有名称、有效修订和至少一个成员")
	}
	path := series{key, b.Id}
	label := strings.TrimSpace(b.Label)
	if _, ok := c.branches[path]; ok || names[label] {
		return fmt.Errorf("清单内的分支名称或标识重复 %s", label)
	}
	positions, err := indexMembers(b.Members)
	if err != nil {
		return err
	}
	names[label] = true
	c.branches[path] = ordered{b, positions}
	return nil
}

func indexMembers(members []*meta.OrderedMember) (map[string]int, error) {
	positions := make(map[string]int, len(members))
	labels := make(map[string]bool, len(members))
	for i, m := range members {
		if m == nil || invalidID(m.Id) || blank(m.Label) {
			return nil, fmt.Errorf("请填写有效的成员标识和名称")
		}
		label := strings.TrimSpace(m.Label)
		if _, ok := positions[m.Id]; ok || labels[label] {
			return nil, fmt.Errorf("分支内的成员名称或标识重复 %s", label)
		}
		positions[m.Id] = i
		labels[label] = true
	}
	return positions, nil
}

func (c *Catalog) addType(t *meta.MetaSchema) error {
	fields := make(map[string]*meta.PropertyDef, len(t.Properties))
	for _, f := range t.Properties {
		if f == nil || invalidID(f.Key) || fields[f.Key] != nil {
			return fmt.Errorf("属性标识无效或重复")
		}
		fields[f.Key] = f
	}
	for _, f := range t.Properties {
		if err := c.validateField(f, fields); err != nil {
			return err
		}
	}
	for _, q := range t.Questions {
		if err := c.addQuestion(binding{q, t, fields}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Catalog) validateField(f *meta.PropertyDef, fields map[string]*meta.PropertyDef) error {
	if !wikirules.OrderedProperty(f.ValueType) {
		if f.OrderedSetId != "" || len(f.Ranges) != 0 || f.OwnerRelation != "" {
			return fmt.Errorf("普通属性不能同时承担有序成员含义 %s", f.Label)
		}
		return nil
	}
	if !c.hasSet(f.OrderedSetId) || !validOwner(f.OwnerRelation, fields) {
		return fmt.Errorf("请检查「%s」的所属对象和有序清单", f.Label)
	}
	if wikirules.PropertyControl(f.ValueType) == "ordered_set" {
		if len(f.Ranges) != 0 {
			return fmt.Errorf("成员属性不能同时指定区间 %s", f.Label)
		}
		return nil
	}
	return c.validateRanges(f)
}
func (c *Catalog) validateRanges(f *meta.PropertyDef) error {
	if len(f.Ranges) == 0 {
		return fmt.Errorf("区间属性未选择任何区间 %s", f.Label)
	}
	for _, r := range f.Ranges {
		if r == nil || r.SetId != f.OrderedSetId {
			return fmt.Errorf("区间未绑定到该属性的有序清单 %s", f.Label)
		}
		if _, err := c.segment(r.OwnerId, r); err != nil {
			return fmt.Errorf("「%s」%w", f.Label, err)
		}
	}
	return nil
}

// OwnedSet resolves the complete identity, including the owner. Identical
// names or member identifiers in another object are immaterial.
func (c *Catalog) OwnedSet(ownerID, setID string) (*meta.OrderedSet, bool) {
	set, ok := c.sets[scope{ownerID, setID}]
	return set, ok
}
func (c *Catalog) hasSet(id string) bool {
	for key := range c.sets {
		if key.set == id {
			return true
		}
	}
	return false
}

// Set is suitable only when an owner can be resolved uniquely.
func (c *Catalog) Set(id string) (*meta.OrderedSet, bool) {
	var found *meta.OrderedSet
	for key, set := range c.sets {
		if key.set != id {
			continue
		}
		if found != nil {
			return nil, false
		}
		found = set
	}
	return found, found != nil
}
func (c *Catalog) Question(id string) (*meta.QuestionDef, bool) {
	b, ok := c.questions[id]
	return b.question, ok
}
func (c *Catalog) Schema(questionID string) string {
	if b, ok := c.questions[questionID]; ok {
		return b.schema.Id
	}
	return ""
}
