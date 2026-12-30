package biz

import (
	"regexp"
	"slices"
	"strings"

	"example.com/wiki/app/internal/vocabulary"
	"example.com/wiki/gen/wikirules"
	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

type blueprint = meta.MetaSchema
type property = meta.PropertyDef
type section = meta.ContentBlockDef
type definitions map[string]*blueprint

var keySyntax = regexp.MustCompile(`^[\p{L}\d_-]{1,96}$`)

// Dispatch by control while preserving the stored type for identity comparisons.
func propertyControl(f *property) string { return wikirules.PropertyControl(f.ValueType) }
func orderedProperty(f *property) bool   { return wikirules.OrderedProperty(f.ValueType) }
func literalProperty(f *property) bool   { return wikirules.LiteralProperty(f.ValueType) }

func instanceChoices(list string) []string {
	var result []string
	for _, value := range strings.Split(list, "\n") {
		if item := strings.TrimSpace(value); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func normalized(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }

// One candidate per line. Commas are literal. The leftmost name is canonical, the
// remaining names, separated by |, are aliases. No alias may be ambiguous.
func dictionary(list string) (map[string]string, error) {
	names := map[string]string{}
	for _, row := range instanceChoices(list) {
		parts := strings.Split(row, "|")
		for _, name := range parts {
			key := normalized(name)
			if key == "" || names[key] != "" {
				return nil, invalid("候选名称或别名为空或重复：" + name)
			}
			names[key] = strings.TrimSpace(parts[0])
		}
	}
	return names, nil
}

func canonicalize(item *blueprint) {
	item.Title = strings.TrimSpace(item.Title)
	item.Hint = strings.TrimSpace(item.Hint)
	item.InstanceList = strings.Join(instanceChoices(item.InstanceList), "\n")
	if item.Kind == "" {
		item.Kind = "entity"
	}
	if item.InstancePolicy == "" {
		item.InstancePolicy = "free"
	}
	normalizeLists(item)
}

// The protobuf wire and the stored [] represent the same empty repeated field.
func normalizeLists(item *blueprint) {
	if len(item.Questions) == 0 {
		item.Questions = nil
	}
	if len(item.OrderedSets) == 0 {
		item.OrderedSets = nil
	}
	for _, q := range item.Questions {
		if q != nil && len(q.AxisIds) == 0 {
			q.AxisIds = nil
		}
	}
	for _, field := range item.Properties {
		if field == nil {
			continue
		}
		canonicalizeProperty(field)
	}
	for _, block := range item.Blocks {
		if block == nil {
			continue
		}
		block.Title = strings.TrimSpace(block.Title)
		if block.Rule == "" {
			block.Rule = "summary"
		}
	}
}

func canonicalizeProperty(field *property) {
	if field.RefRelationProp != "" && (field.ValuePolicy == "" || field.ValuePolicy == "free") {
		// A reference always denotes its owner's actual, strict set of values.
		field.ValuePolicy = "strict"
	}
	if field.ValuePolicy == "" {
		field.ValuePolicy = "free"
	}
	if len(field.Ranges) == 0 {
		field.Ranges = nil
	}
	field.Options = strings.ReplaceAll(field.Options, "\r\n", "\n")
	field.Label = strings.TrimSpace(field.Label)
	if field.Label == "" {
		field.Label = field.Key
	}
}

func definition(item *gen.MetaSchema) (*blueprint, error) {
	result := &blueprint{Id: item.ID.String(), SpaceId: item.SpaceId, SchemaKey: item.SchemaKey, Title: item.Title, Version: item.Version, Kind: item.Kind, InstancePolicy: item.InstancePolicy, InstanceList: item.InstanceList, Hint: item.Hint, Backfill: item.Backfill}
	if len(item.Properties) > 0 && strictSource(item.Properties, &result.Properties) != nil {
		return nil, invalid("属性定义无效")
	}
	if len(item.Blocks) > 0 && strictSource(item.Blocks, &result.Blocks) != nil {
		return nil, invalid("板块定义无效")
	}
	if len(item.Questions) > 0 && strictSource(item.Questions, &result.Questions) != nil {
		return nil, invalid("问题定义无效")
	}
	if len(item.OrderedSets) > 0 && strictSource(item.OrderedSets, &result.OrderedSets) != nil {
		return nil, invalid("有序清单无效")
	}
	result.CoverageReview = item.CoverageReview
	canonicalize(result)
	return result, nil
}

func validateDefinition(item *blueprint) error {
	if !keySyntax.MatchString(item.SchemaKey) || item.Title == "" {
		return invalid("请填写有效的类型标识与名称")
	}
	if item.Kind != "entity" && item.Kind != "record" {
		return invalid("请选择实体或记录")
	}
	if item.Kind == "record" && (item.InstancePolicy != "free" || item.InstanceList != "") {
		return invalid("记录类型不能限定实体清单")
	}
	if !validInstancePolicy(item.InstancePolicy, item.InstanceList) {
		return invalid("请填写实体清单")
	}
	if _, err := dictionary(item.InstanceList); err != nil {
		return err
	}
	if err := validatePropertyList(item.Properties); err != nil {
		return err
	}
	return validateSections(item.Blocks)
}

func validatePropertyList(fields []*property) error {
	keys := map[string]bool{}
	var owner string
	for _, field := range fields {
		if field == nil || !keySyntax.MatchString(field.Key) || keys[field.Key] {
			return invalid("属性标识无效或重复")
		}
		keys[field.Key] = true
		if field.Applicability && propertyControl(field) == "relation" {
			if owner != "" {
				return invalid("请指定唯一的适用对象关联")
			}
			owner = field.Key
		}
		if err := validateProperty(field); err != nil {
			return err
		}
	}
	return nil
}
func validateProperty(field *property) error {
	if !vocabulary.Valid(field.Comparison) || field.Comparison != "" && (propertyControl(field) != "text" || field.RefRelationProp != "") {
		return invalid("自定义取值规则须由基础文本属性声明")
	}
	if field.Applicability && orderedProperty(field) {
		return invalid("有序条件须使用对应的问题定义")
	}
	return validateFieldKind(field)
}
func validateFieldKind(field *property) error {
	control := propertyControl(field)
	if control == "" {
		return invalid("不支持的属性类型：" + field.Key)
	}
	if (control == "relation") != (field.TargetType != "") {
		return invalid("请检查关联目标：" + field.Label)
	}
	if field.Multiple && control == "date" {
		return invalid("日期只能填写一个值")
	}
	return validateOptions(field)
}
func validateOptions(field *property) error {
	if field.RefRelationProp != "" {
		if field.Options != "" || propertyControl(field) != "text" || field.ValuePolicy != "strict" {
			return invalid("动态清单只能引用一个基础取值来源")
		}
		return nil
	}
	if propertyControl(field) != "text" && (field.Options != "" || field.ValuePolicy != "free") {
		return invalid("候选值仅适用于文本")
	}
	if field.ValuePolicy == "free" && field.Options != "" {
		return invalid("保留候选值时，请选择推荐清单或仅限清单")
	}
	if !validInstancePolicy(field.ValuePolicy, field.Options) {
		return invalid("请为属性设置候选值：" + field.Label)
	}
	_, err := literalOptions(field.Options)
	return err
}

// Text candidates are source values. Alias syntax applies to identities only.
func literalOptions(lines string) ([]string, error) {
	if lines == "" {
		return nil, nil
	}
	values := strings.Split(lines, "\n")
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) == "" || seen[v] {
			return nil, invalid("候选值为空或重复")
		}
		seen[v] = true
	}
	return values, nil
}
func validateSections(blocks []*section) error {
	keys, titles := map[string]bool{}, map[string]bool{}
	for _, block := range blocks {
		if block == nil || !keySyntax.MatchString(block.Key) || keys[block.Key] {
			return invalid("板块标识无效或重复")
		}
		if block.Title == "" || titles[normalized(block.Title)] || strings.ContainsAny(block.Title, "\r\n") {
			return invalid("板块名称为空或重复")
		}
		if !slices.Contains([]string{"summary", "items", "procedure"}, block.Rule) {
			return invalid("不支持的板块类型：" + block.Title)
		}
		keys[block.Key], titles[normalized(block.Title)] = true, true
	}
	return nil
}

func propertyByKey(item *blueprint, key string) *property {
	if item == nil {
		return nil
	}
	for _, p := range item.Properties {
		if p != nil && p.Key == key {
			return p
		}
	}
	return nil
}

func (types definitions) dependencies(item *blueprint) []string {
	var issues []string
	for _, p := range item.Properties {
		if propertyControl(p) == "relation" {
			target := types[p.TargetType]
			if target == nil || target.Kind != "entity" {
				issues = append(issues, item.Title+" · "+relationName(p)+" 必须指向同空间的实体类型")
			}
		}
		if p.RefRelationProp != "" && !types.supports(item, p) {
			issues = append(issues, item.Title+" · "+p.Label+" 的动态取值依赖无效，请重新选择关联对象与候选属性")
		}
	}
	return issues
}
func (types definitions) supports(item *blueprint, field *property) bool {
	relation, key, ok := strings.Cut(field.RefRelationProp, ".")
	ref := propertyByKey(item, relation)
	if !ok || ref == nil || propertyControl(ref) != "relation" || field.Applicability && !ref.Applicability {
		return false
	}
	target := propertyByKey(types[ref.TargetType], key)
	return target != nil && target.ValueType == field.ValueType && target.RefRelationProp == ""
}
func relationName(p *property) string {
	if p.Required {
		return "必填关联 " + p.Label
	}
	return "关联 " + p.Label
}
