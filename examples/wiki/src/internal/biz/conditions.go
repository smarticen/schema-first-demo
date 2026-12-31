package biz

import (
	"cmp"
	"slices"
	"strings"

	"github.com/samber/lo"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// The same resolver is used by the compiler and both search channels.
// A field's position and display name never determine its semantics.
type subjectValues struct {
	attributes  map[string]string
	comparisons map[string]string
	schema      *blueprint
	facts       []*wiki.AttributeFact
}
type scopeResolver struct {
	schema  *blueprint
	resolve func(*property, string) (string, error)
	lookup  func(string) *subjectValues
}
type scopeShape struct {
	owner *property
	axes  map[string]*property
}

func dimensions(t *blueprint) scopeShape {
	shape := scopeShape{axes: map[string]*property{}}
	if t != nil {
		for _, f := range t.Properties {
			if !f.Applicability {
				continue
			}
			if propertyControl(f) == "relation" {
				shape.owner = f
			} else {
				shape.axes[f.Key] = f
			}
		}
	}
	return shape
}
func (p *publicationPlan) resolver(t *blueprint) scopeResolver {
	return scopeResolver{t, func(owner *property, label string) (string, error) {
		return p.relations(owner, packChoices([]string{label}))
	}, func(key string) *subjectValues {
		c := p.current[key]
		if c == nil || c.page.Archived {
			return nil
		}
		return &subjectValues{c.page.Attributes, c.page.Comparisons, c.schema, c.facts}
	}}
}
func (v *subjectValues) belongsTo(owner *property) bool {
	return v != nil && v.schema != nil && v.schema.Id == owner.TargetType
}

func (r scopeResolver) subject(owner *property, key string) *subjectValues {
	if owner == nil || key == "" || r.lookup == nil {
		return nil
	}
	v := r.lookup(key)
	if !v.belongsTo(owner) {
		return nil
	}
	return v
}

func (r scopeResolver) domain(f *property, subject string) (vocabulary.Domain, error) {
	d := vocabulary.Domain{}
	if f == nil || !literalProperty(f) {
		return d, invalid("适用条件所在属性已删除或类型不符，请检查原稿")
	}
	if f.RefRelationProp == "" {
		d.Mode = f.Comparison
		if f.ValuePolicy == "strict" {
			d.Catalog = packChoices(strings.Split(f.Options, "\n"))
		}
		return d, nil
	}
	return r.dynamicDomain(f, subject)
}

func (r scopeResolver) dynamicDomain(f *property, subject string) (vocabulary.Domain, error) {
	d := vocabulary.Domain{}
	owner := dimensions(r.schema).owner
	relation, key, ok := strings.Cut(f.RefRelationProp, ".")
	target := r.subject(owner, subject)
	if target == nil || !ok || owner.Key != relation {
		return d, invalid("缺少适用对象，无法检查 " + f.Label)
	}
	field := propertyByKey(target.schema, key)
	if field == nil || propertyControl(field) != "text" || field.RefRelationProp != "" {
		return d, invalid("关联对象的候选清单已变更，请检查 " + f.Label)
	}
	d.Mode = cmp.Or(target.comparisons[key], field.Comparison)
	d.Catalog = target.attributes[key]
	if d.Catalog == "" {
		return d, invalid("关联对象未声明取值：" + f.Label)
	}
	return d, nil
}

func declaredScopes(snap Snapshot) (map[string][]*scope, error) {
	value := cmp.Or(snap.Attributes["@scopes"], snap.Attributes["scopes"])
	if value == "" {
		return nil, nil
	}
	var rows map[string][]*scope
	if err := strictSource([]byte(value), &rows); err != nil {
		return nil, invalid("条件配对格式无效")
	}
	for key, list := range rows {
		if key != "*" && snap.Content != "" {
			if _, err := snap.Section(key); err != nil {
				return nil, invalid("条件对应的段落不存在：" + key)
			}
		}
		if len(list) == 0 || slices.Contains(list, nil) {
			return nil, invalid("每组条件至少需要一行完整的对应关系")
		}
	}
	return rows, nil
}

func (r scopeResolver) conditions(snap Snapshot, attrs map[string]string, anchor string) ([]*scope, error) {
	declarations, err := declaredScopes(snap)
	if err != nil {
		return nil, err
	}
	base := []*scope{{}}
	for _, key := range []string{"*", anchor} {
		if rows := declarations[key]; rows != nil {
			base, err = r.narrow(rows, base)
			if err != nil {
				return nil, err
			}
		}
	}
	// Only explicit source and anchor rows can bind paragraph subjects.
	owner := dimensions(r.schema).owner
	var owners []string
	if owner != nil {
		owners = choices(attrs[owner.Key])
	}
	for _, one := range base {
		if one.Subject != "" && owner != nil && !slices.Contains(owners, one.Subject) {
			return nil, invalid("该条目的适用对象未在本页实际关联")
		}
		if err = r.bind(one); err != nil {
			return nil, err
		}
	}
	return base, nil
}

func (r scopeResolver) narrow(rows, parents []*scope) ([]*scope, error) {
	var result []*scope
	shape := dimensions(r.schema)
	for _, row := range rows {
		if err := r.identify(shape, row, parents); err != nil {
			return nil, err
		}
		items := r.within(shape, row, parents)
		if len(items) == 0 {
			return nil, invalid("条目的适用条件超出原稿范围或缺少明确的对象配对")
		}
		result = append(result, items...)
	}
	return result, nil
}

// Inherited subjects already point to resolved, stable page keys.
func (r scopeResolver) identify(shape scopeShape, row *scope, parents []*scope) error {
	if row.Subject == "" {
		row.Subject = parents[0].Subject
		if slices.ContainsFunc(parents[1:], func(parent *scope) bool { return parent.Subject != row.Subject }) {
			return invalid("原稿涉及不同对象，请逐行指定适用对象")
		}
		return nil
	}
	if shape.owner == nil || r.resolve == nil {
		return invalid("请先定义适用对象的关联属性")
	}
	ref, err := r.resolve(shape.owner, row.Subject)
	if err == nil {
		row.Subject = ref
	}
	return err
}

// Each surviving parent contributes one complete tuple. Inheriting the first
// matching tuple alone makes the result depend on source row order.
func (r scopeResolver) within(shape scopeShape, row *scope, parents []*scope) []*scope {
	var items []*scope
	for _, parent := range parents {
		if parent.Subject != "" && parent.Subject != row.Subject {
			continue
		}
		fields, ok := r.narrowValues(shape, row, parent)
		if !ok || !validFlags(shape, row, parent) {
			continue
		}
		for _, key := range row.Unknown {
			delete(fields, key)
		}
		all := inheritFlag(parent.Unrestricted, row.Unrestricted, row.Unknown, row.Values)
		unknown := inheritFlag(parent.Unknown, row.Unknown, row.Unrestricted, row.Values)
		items = append(items, &scope{Subject: row.Subject, Values: fields, Unrestricted: all, Unknown: unknown})
	}
	return items
}

func (r scopeResolver) narrowValues(shape scopeShape, row, parent *scope) (map[string]string, bool) {
	fields := lo.Assign(parent.Values)
	for key, value := range row.Values {
		field := shape.axes[key]
		if !criteria.ValidLiteral(field, value) {
			return nil, false
		}
		d, err := r.domain(field, row.Subject)
		if err != nil || d.Check(value) != nil || fields[key] != "" && d.Compare(fields[key], value) != vocabulary.Covered {
			return nil, false
		}
		fields[key] = value
	}
	return fields, true
}

func inheritFlag(parent, add, remove []string, values map[string]string) []string {
	result := lo.Without(lo.Union(parent, add), remove...)
	result = slices.DeleteFunc(result, func(k string) bool { return values[k] != "" })
	slices.Sort(result)
	return nilIfEmpty(result)
}

func validFlags(shape scopeShape, row, parent *scope) bool {
	if len(row.Unrestricted)+len(row.Unknown) == 0 {
		return true
	}
	flags := slices.Concat(row.Unrestricted, row.Unknown)
	return len(lo.Keyify(flags)) == len(flags) && !lo.Some(row.Unrestricted, parent.Unknown) &&
		lo.EveryBy(flags, func(k string) bool { return shape.axes[k] != nil && !lo.HasKey(row.Values, k) }) &&
		lo.EveryBy(row.Unrestricted, func(k string) bool { return !lo.HasKey(parent.Values, k) })
}

func boundAxes(row *scope) []string {
	return append(lo.Keys(row.Values), row.Unrestricted...)
}

func (r scopeResolver) bind(row *scope) error {
	row.Catalogs, row.Comparisons, row.ContextEvidence = nil, nil, nil
	shape := dimensions(r.schema)
	if row.Subject != "" && r.subject(shape.owner, row.Subject) == nil {
		return invalid("找不到当前条目的适用对象")
	}
	if !validFlags(shape, row, &scope{}) {
		return invalid("适用条件缺失或重复，请检查原稿")
	}
	for _, key := range boundAxes(row) {
		if err := r.bindAxis(row, key, shape.axes[key]); err != nil {
			return err
		}
	}
	slices.Sort(row.ContextEvidence)
	return nil
}

// "All" removes an equality within the domain. It never removes the domain
// or the original evidence defining the selected object's allowed values.
func (r scopeResolver) bindAxis(row *scope, key string, f *property) error {
	d, err := r.domain(f, row.Subject)
	if err != nil {
		return err
	}
	value, explicit := row.Values[key]
	if !vocabulary.Valid(d.Mode) || explicit && (!criteria.ValidLiteral(f, value) || d.Check(value) != nil) {
		return invalid("适用条件不符合属性定义，请检查 " + key)
	}
	if !r.addContext(row, f, d) {
		return invalid("缺少关联清单的原文依据，请检查 " + key)
	}
	// Literal is currently the only accepted mode and is implicit on the wire.
	if d.Catalog != "" {
		if row.Catalogs == nil {
			row.Catalogs = map[string]string{}
		}
		row.Catalogs[key] = d.Catalog
	}
	return nil
}

// Each dynamic catalog needs its own field's original evidence. Another
// field with a coincidentally equal value cannot supply a missing anchor.
func (r scopeResolver) addContext(row *scope, f *property, d vocabulary.Domain) bool {
	if f.RefRelationProp == "" {
		return true
	}
	_, field, _ := strings.Cut(f.RefRelationProp, ".")
	target := r.lookup(row.Subject)
	var supported []string
	source := servingTopic{facts: target.facts}
	for raw, ref := range source.fieldEvidence(field) {
		supported = append(supported, choices(raw)...)
		row.ContextEvidence = uniqueAppend(row.ContextEvidence, ref)
	}
	values := choices(d.Catalog)
	return len(values) != 0 && lo.Every(supported, values)
}

func scopeDomain(row *scope, key string) vocabulary.Domain {
	return vocabulary.Domain{Mode: row.Comparisons[key], Catalog: row.Catalogs[key]}
}
