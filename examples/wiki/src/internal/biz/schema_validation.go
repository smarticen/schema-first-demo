package biz

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Compile once for each frozen type. Only declared attributes are projected
// out of connector config. Business constraints that need other pages run
// against the complete in-memory publication, never against an old DB row.
func compileAttributes(t *blueprint) (*jsonschema.Schema, error) {
	props := map[string]any{}
	required := []string{}
	for _, p := range t.Properties {
		rule := map[string]any{"type": "string", "minLength": 1}
		if p.ValuePolicy == "strict" && p.RefRelationProp == "" {
			names, err := literalOptions(p.Options)
			if err != nil {
				return nil, err
			}
			rule["enum"] = names
		}
		if p.Multiple {
			rule = map[string]any{"type": "array", "items": rule, "minItems": 1, "uniqueItems": true}
		}
		props[p.Key] = rule
		if p.Required {
			required = append(required, p.Key)
		}
	}
	raw := map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	var schema any
	if err := json.Unmarshal(definitionJSON(raw), &schema); err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	const resource = "urn:wiki:attributes"
	if err := c.AddResource(resource, schema); err != nil {
		return nil, err
	}
	return c.Compile(resource)
}

func (p *publicationPlan) checkAttributes(page *candidate) error {
	if page.schema == nil || page.page.Archived {
		return nil
	}
	validator, err := p.validator(page.schema)
	if err != nil {
		return err
	}
	if err := p.checkHiddenValues(page); err != nil {
		return err
	}
	object, err := p.attributeObject(page)
	if err != nil {
		return err
	}
	if err := validator.Validate(object); err != nil {
		return invalid("属性与「" + page.schema.Title + "」的取值范围不符")
	}
	return nil
}

// Recheck every original scalar, including values hidden by a merge.
// Two valid but different values are still invalid for a scalar field.
func (p *publicationPlan) checkHiddenValues(c *candidate) error {
	for _, fact := range c.facts {
		if fact == nil || propertyByKey(c.schema, fact.Key) == nil {
			return invalid("属性观察缺少对应定义")
		}
		if fact.Value == c.page.Attributes[fact.Key] {
			continue
		}
		field := propertyByKey(c.schema, fact.Key)
		if field.Multiple {
			continue
		}
		rows := valueRows(fact.Value)
		if len(rows) != 1 || blankValue(rows[0].Value) {
			return invalid("请核对单值属性「" + field.Label + "」的原稿取值")
		}
		if err := p.checkValue(c, field, &rows[0]); err != nil {
			return err
		}
		if packRows(rows) != c.page.Attributes[fact.Key] {
			return invalid("单值属性「" + field.Label + "」存在不同的原稿取值，需先明确唯一值")
		}
	}
	return nil
}

func (p *publicationPlan) attributeObject(page *candidate) (map[string]any, error) {
	object := map[string]any{}
	for key, raw := range page.page.Attributes {
		field := propertyByKey(page.schema, key)
		if field == nil {
			return nil, invalid("页面残留已移除的属性 " + key)
		}
		if err := p.validateValues(page, field, raw); err != nil {
			return nil, err
		}
		values := choices(raw)
		if field.Multiple {
			array := make([]any, 0, len(values))
			for _, v := range slices.Compact(slices.Sorted(slices.Values(values))) {
				array = append(array, v)
			}
			object[key] = array
		} else {
			object[key] = values[0]
		}
	}
	for _, f := range page.schema.Properties {
		if f.Required && object[f.Key] == nil {
			return nil, invalid("缺少必填属性 " + f.Label)
		}
	}
	return object, nil
}

func (p *publicationPlan) validateValues(c *candidate, f *property, raw string) error {
	values := valueRows(raw)
	if len(values) == 0 || !f.Multiple && len(values) != 1 {
		return invalid("属性的取值数量不符 " + f.Label)
	}
	for i := range values {
		row := &values[i]
		if blankValue(row.Value) {
			return invalid("空属性值无效 " + f.Label)
		}
		if err := p.checkValue(c, f, row); err != nil {
			return err
		}
	}
	if f.ValueType == "ordered_set" || f.ValueType == "range" {
		c.page.Attributes[f.Key] = packRows(values)
	}
	return nil
}

func (p *publicationPlan) checkValue(c *candidate, f *property, row *attributeChoice) error {
	if f.ValueType == "ordered_set" || f.ValueType == "range" {
		return p.checkOrdered(c, f, row)
	}
	if row.Point != nil || row.Owner != "" && f.RefRelationProp == "" {
		return invalid("属性类型不符 " + f.Label)
	}
	switch f.ValueType {
	case "date":
		if !criteria.ValidDate(row.Value) {
			return invalid("日期无效 " + f.Label)
		}
	case "relation":
		return p.checkRelation(f, row.Value)
	case "text":
		return p.checkText(c, f, *row)
	}
	return nil
}

func (p *publicationPlan) checkRelation(f *property, value string) error {
	target := p.current[value]
	if target == nil || target.page.Archived || target.page.SchemaId != f.TargetType {
		return invalid("关联目标无效 " + f.Label)
	}
	return nil
}

func (p *publicationPlan) checkText(c *candidate, f *property, row attributeChoice) error {
	if f.RefRelationProp != "" {
		return p.verifyReference(c, f, row)
	}
	if f.ValuePolicy == "strict" && !slices.Contains(strings.Split(f.Options, "\n"), row.Value) {
		return invalid("属性「" + f.Label + "」不符合取值清单")
	}
	return nil
}

func (p *publicationPlan) validator(schema *blueprint) (*jsonschema.Schema, error) {
	if validator := p.validators[schema.Id]; validator != nil {
		return validator, nil
	}
	compiled, err := compileAttributes(schema)
	if err != nil {
		return nil, err
	}
	p.validators[schema.Id] = compiled
	return compiled, nil
}

// Match a value against the actual linked entity, never against the union
// of all allowed values or against optional dependency hints.
func (p *publicationPlan) verifyReference(c *candidate, f *property, row attributeChoice) error {
	rel, key, _ := strings.Cut(f.RefRelationProp, ".")
	refs := choices(c.page.Attributes[rel])
	if len(refs) == 0 {
		return invalid("动态取值缺少关联 " + rel)
	}
	if row.Owner == "" && len(refs) > 1 {
		return invalid("请为「" + f.Label + "」逐项明确关联对象")
	}
	for _, ref := range refs {
		target := p.current[ref]
		if target == nil || target.page.Archived {
			continue
		}
		if row.Owner != "" && row.Owner != target.page.TopicId {
			continue
		}
		if slices.Contains(choices(target.page.Attributes[key]), row.Value) {
			return nil
		}
	}
	return invalid("属性 " + f.Label + " 不符合实际关联对象的取值清单")
}

func inputFields(s Snapshot) (map[string]string, error) {
	if raw, found := s.Attributes["@values"]; found {
		return parseAttributes(raw)
	}
	attrs := map[string]string{}
	for key, value := range s.Attributes {
		if !isSystemField(key) {
			attrs[key] = packChoices([]string{value})
		}
	}
	return attrs, nil
}

func (c *candidate) setComparisons(s Snapshot, fields map[string]string) error {
	if c.page.Comparisons == nil {
		c.page.Comparisons = map[string]string{}
	}
	if s.Attributes["@rules"] == "" {
		return nil
	}
	var rules map[string]string
	if err := strictSource([]byte(s.Attributes["@rules"]), &rules); err != nil || rules == nil {
		return invalid("原稿取值规则无效")
	}
	for k, mode := range rules {
		f := propertyByKey(c.schema, k)
		if !validOverride(f, mode, fields[k]) {
			return invalid("不能指定解释规则：" + k)
		}
		if old, ok := c.page.Comparisons[k]; ok && old != mode {
			return invalid("同一对象有冲突的解释规则：" + k)
		}
		c.page.Comparisons[k] = mode
	}
	return nil
}

func validOverride(f *property, mode, value string) bool {
	return f != nil && f.ValueType == "text" && f.RefRelationProp == "" && !f.Applicability && strings.TrimSpace(value) != "" && mode != "" && vocabulary.Valid(mode)
}
func (p *publicationPlan) extract(c *candidate, snap Snapshot, origins map[string]string) (map[string]string, error) {
	attrs := map[string]string{}
	if c.schema == nil {
		return attrs, nil
	}
	fields, err := p.attributeInput(c.schema, snap, origins)
	if err != nil {
		return nil, err
	}
	for _, f := range c.schema.Properties {
		value, provided := fields[f.Key]
		if !provided {
			continue
		}
		prepared, err := p.fieldValue(c, snap, f, value)
		if err != nil {
			return nil, err
		}
		attrs[f.Key] = prepared
	}
	return attrs, nil
}

func (p *publicationPlan) fieldValue(c *candidate, snap Snapshot, f *property, value string) (string, error) {
	rows := valueRows(value)
	if len(rows) == 0 || !f.Multiple && len(rows) != 1 {
		return "", invalid("属性取值数量无效 " + f.Label)
	}
	if f.ValueType == "relation" {
		for _, row := range rows {
			if row.Owner != "" || row.Point != nil {
				return "", invalid("关联属性只能引用实体 " + f.Label)
			}
		}
		return p.resolveRelation(snap, f, value)
	}
	if f.ValueType == "text" && f.ValuePolicy == "suggested" {
		p.suggest(c, snap, f, rows)
	}
	if f.Multiple && len(rows) > 1 {
		return mergeChoices("", packRows(rows)), nil
	}
	return packRows(rows), nil
}
func (p *publicationPlan) suggest(c *candidate, snap Snapshot, f *property, rows []attributeChoice) {
	options := strings.Split(f.Options, "\n")
	for _, row := range rows {
		if slices.Contains(options, row.Value) {
			continue
		}
		p.issues = append(p.issues, &meta.GovernanceIssue{Kind: "suggested_value", SchemaId: c.schema.Id, PageKey: c.page.PageKey, SourceId: snap.ID, Detail: f.Label + " · " + row.Value})
	}
}

func (p *publicationPlan) relationTarget(f *property, ref string) (*candidate, error) {
	if topic, registered := p.nextRegistry[ref]; registered {
		target := p.current[topic.Key]
		if topic.Retired || topic.Schema != f.TargetType || target == nil || target.page.TopicId != ref {
			return nil, invalid("关联对象不可用，请核对类型和对象")
		}
		return target, nil
	}
	if target := p.current[p.redirect(ref)]; target != nil {
		return target, nil
	}
	if _, reserved := p.redirects[ref]; reserved || exactReference(ref) || p.schema.queued[f.TargetType] == nil {
		return nil, invalid("关联对象不可用，请核对类型和对象")
	}
	return p.namedRelation(f, ref)
}

func (p *publicationPlan) relations(f *property, value string) (string, error) {
	refs := choices(value)
	if len(refs) == 0 || !f.Multiple && len(refs) != 1 {
		return "", invalid("关联数量无效 " + f.Label)
	}
	for i, ref := range refs {
		target, err := p.relationTarget(f, ref)
		if err != nil {
			return "", err
		}
		if target == nil || target.page.Archived || target.page.SchemaId != f.TargetType {
			return "", invalid("找不到关联实体 " + ref)
		}
		refs[i] = target.page.PageKey
	}
	slices.Sort(refs)
	return packChoices(slices.Compact(refs)), nil
}
