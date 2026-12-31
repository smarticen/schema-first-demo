package biz

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// The generated API stores attribute values in a string map. Keep common
// scalars as-is. A list, owner/value pairing or ordered point uses one JSON
// array. A literal beginning with '[' is escaped as a one-element array.
type attributeChoice struct {
	Owner string      `json:"owner,omitempty"`
	Value string      `json:"value,omitempty"`
	Point *meta.Point `json:"point,omitempty"`
}

func packChoices(values []string) string {
	switch len(values) {
	case 0:
		return ""
	case 1:
		if !strings.HasPrefix(values[0], "[") {
			return values[0]
		}
	}
	return definitionText(values)
}
func choices(raw string) []string {
	return choiceValues(valueRows(raw))
}

func choiceValues(rows []attributeChoice) []string {
	return lo.Map(rows, func(row attributeChoice, _ int) string { return row.Value })
}

// Used after input validation. A malformed legacy list cannot confer a
// match, regardless of the strings it contains.
func valueRows(raw string) []attributeChoice {
	if raw == "" {
		return nil
	}
	if raw[0] != '[' {
		return []attributeChoice{{Value: raw}}
	}
	var values []string
	if json.Unmarshal([]byte(raw), &values) == nil {
		return lo.Map(values, func(value string, _ int) attributeChoice { return attributeChoice{Value: value} })
	}
	var rows []attributeChoice
	if json.Unmarshal([]byte(raw), &rows) != nil {
		return nil
	}
	return rows
}

func structuredChoice(row attributeChoice) bool {
	return row.Owner != "" || row.Point != nil
}

func packRows(rows []attributeChoice) string {
	if slices.ContainsFunc(rows, structuredChoice) {
		return definitionText(rows)
	}
	return packChoices(choiceValues(rows))
}

// Sorting serialized rows, not display strings, preserves complete
// object/value pairs and identically named members of different branches.
func mergeChoices(a, b string) string {
	rows := lo.KeyBy(append(valueRows(a), valueRows(b)...), func(row attributeChoice) string { return definitionText(row) })
	return packRows(lo.Map(slices.Sorted(maps.Keys(rows)), func(key string, _ int) attributeChoice { return rows[key] }))
}
func attributeMatches(raw, wanted string) bool {
	return matchesChoices(valueRows(raw), wanted)
}

func matchesChoices(rows []attributeChoice, wanted string) bool {
	if len(rows) == 0 || strings.TrimSpace(wanted) == "" {
		return false
	}
	if rows[0].Point == nil {
		return slices.ContainsFunc(rows, func(row attributeChoice) bool { return row.Value == wanted })
	}
	var q attributeChoice
	if strictSource([]byte(wanted), &q) != nil || q.Point == nil || q.Value != "" {
		return false
	}
	return slices.ContainsFunc(rows, func(row attributeChoice) bool {
		return row.Point != nil && row.Owner == q.Owner && *row.Point == *q.Point
	})
}

func parseAttributes(raw string) (map[string]string, error) {
	var obj map[string]json.RawMessage
	if err := strictSource([]byte(raw), &obj); err != nil || obj == nil {
		return nil, invalid("原稿属性格式错误或含重复标识")
	}
	fields := make(map[string]string, len(obj))
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		value, err := inputValue(obj[k])
		if err != nil || !keySyntax.MatchString(k) {
			return nil, invalid("请检查原稿的属性和值 " + k)
		}
		fields[k] = value
	}
	return fields, nil
}

func inputValue(raw []byte) (string, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if strings.TrimSpace(text) == "" {
			return "", invalid("空属性值无效")
		}
		return packChoices([]string{text}), nil
	}
	var plain []string
	if json.Unmarshal(raw, &plain) == nil {
		if len(plain) == 0 || slices.ContainsFunc(plain, blankValue) {
			return "", invalid("请提供有效的属性值")
		}
		return packChoices(plain), nil
	}
	var rows []attributeChoice
	if strictSource(raw, &rows) != nil || len(rows) == 0 {
		return "", invalid("属性配对格式无效")
	}
	for _, r := range rows {
		if blankValue(r.Owner) || blankValue(r.Value) {
			return "", invalid("请同时提供对象和值")
		}
	}
	return packRows(rows), nil
}
func blankValue(s string) bool { return strings.TrimSpace(s) == "" }

// Expand the string-map API's list representation into typed source arrays.
// No second interpretation of strings is performed by parseAttributes.
func classifiedValues(values map[string]string) (string, error) {
	result := make(map[string]any, len(values))
	for k, v := range values {
		if strings.HasPrefix(v, "[") {
			if _, err := inputValue([]byte(v)); err != nil {
				return "", err
			}
			result[k] = json.RawMessage(v)
		} else {
			result[k] = v
		}
	}
	return definitionText(result), nil
}
