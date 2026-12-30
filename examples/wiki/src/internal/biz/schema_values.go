package biz

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	meta "example.com/wiki/internal/biz/contracts/meta_schema"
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
	return string(definitionJSON(values))
}
func choices(raw string) []string {
	rows := valueRows(raw)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Value)
	}
	return out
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
		rows := make([]attributeChoice, len(values))
		for i, v := range values {
			rows[i].Value = v
		}
		return rows
	}
	var rows []attributeChoice
	if json.Unmarshal([]byte(raw), &rows) != nil {
		return nil
	}
	return rows
}

func packRows(rows []attributeChoice) string {
	var scalar []string
	for _, row := range rows {
		if row.Owner != "" || row.Point != nil {
			return string(definitionJSON(rows))
		}
		scalar = append(scalar, row.Value)
	}
	return packChoices(scalar)
}

// Sorting serialized rows, not display strings, preserves complete
// object/value pairs and identically named members of different branches.
func mergeChoices(a, b string) string {
	distinct := map[string]attributeChoice{}
	for _, row := range append(valueRows(a), valueRows(b)...) {
		distinct[string(definitionJSON(row))] = row
	}
	result := make([]attributeChoice, 0, len(distinct))
	for _, key := range slices.Sorted(maps.Keys(distinct)) {
		result = append(result, distinct[key])
	}
	return packRows(result)
}
func attributeMatches(raw, wanted string) bool {
	rows := valueRows(raw)
	if len(rows) == 0 || strings.TrimSpace(wanted) == "" {
		return false
	}
	if rows[0].Point == nil {
		return slices.Contains(choices(raw), wanted)
	}
	var q attributeChoice
	if strictSource([]byte(wanted), &q) != nil || q.Point == nil || q.Value != "" {
		return false
	}
	for _, row := range rows {
		if row.Point != nil && row.Owner == q.Owner && *row.Point == *q.Point {
			return true
		}
	}
	return false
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
	return string(definitionJSON(result)), nil
}
