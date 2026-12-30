package biz

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	gen "example.com/wiki/internal/biz"
)

// A descriptive label may be changed without changing the stable key.
// Preserve all bindings; once ambiguous, the label can never auto-fill a
// different field. Explicitly keyed input remains available.
type labelKeys map[string]string

func (names labelKeys) bind(label, key string) {
	if old, found := names[label]; found && old != key {
		names[label] = ""
		return
	}
	names[label] = key
}

func (h *schemaHistory) loadProperties(ctx context.Context, db gen.Statements, space string) error {
	h.properties = map[string]labelKeys{}
	return each(ctx, db, gen.QueryPropertyNames, func(rows *sql.Rows) error {
		var id, label, key string
		if err := rows.Scan(&id, &label, &key); err != nil {
			return err
		}
		if h.properties[id] == nil {
			h.properties[id] = labelKeys{}
		}
		h.properties[id].bind(label, key)
		return nil
	}, space)
}

func (e *evolution) propertyLabels(t *blueprint) labelKeys {
	names := labelKeys{}
	maps.Copy(names, e.ledger.properties[t.Id])
	// Include the current definition when upgrading a pre-ledger database,
	// and the proposed definition before its first successful publication.
	for _, schema := range []*blueprint{e.published[t.Id], t} {
		if schema == nil {
			continue
		}
		for _, f := range schema.Properties {
			names.bind(f.Label, f.Key)
		}
	}
	return names
}

// A compact, literal metadata paragraph can supply descriptive properties
// without an external classifier. Never infer relations, dynamic membership,
// intervals, applicability, or a question dimension from ordinary prose.
func literalField(t *blueprint, f *property) bool {
	if f == nil || f.Applicability || f.RefRelationProp != "" || f.OwnerRelation != "" || f.OrderedSetId != "" || len(f.Ranges) > 0 {
		return false
	}
	for _, q := range t.Questions {
		if q.PrimaryField == f.Key || slices.Contains(q.AxisIds, f.Key) {
			return false
		}
	}
	return f.ValueType == "text" || f.ValueType == "date"
}

// Accept a standalone header, optionally preceded by the document title.
// A sentence, code fence, heading or block quote is not a metadata block.
func literalHeader(s Snapshot) (string, []headerLine) {
	if s.Route != "" || s.Attributes["@targets"] != "" || s.Attributes["@values"] != "" {
		return "", nil
	}
	parts := paragraphs(s.Content)
	first := parts[0]
	anchor := "p1"
	if strings.HasPrefix(first, "# ") {
		_, rest, _ := strings.Cut(first, "\n")
		first = strings.TrimSpace(rest)
		if first == "" && len(parts) > 1 {
			first, anchor = parts[1], "p2"
		}
	}
	if !s.selected(anchor) || isDeclaration(first) || !strings.ContainsAny(first, ":：") {
		return "", nil
	}
	var rows []headerLine
	for _, line := range strings.Split(first, "\n") {
		row, ok := readHeaderLine(line)
		if !ok {
			return "", nil
		}
		rows = append(rows, row)
	}
	return anchor, rows
}

type headerLine struct{ label, value string }

func readHeaderLine(line string) (headerLine, bool) {
	i := strings.IndexAny(line, ":：")
	if i < 1 || strings.IndexAny(line, "`~>#*|-\t ") == 0 {
		return headerLine{}, false
	}
	_, width := utf8.DecodeRuneInString(line[i:])
	return headerLine{strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+width:])}, true
}

func headerValues(t *blueprint, names labelKeys, lines []headerLine, explicit map[string]string) (map[string][]string, error) {
	values := map[string][]string{}
	for _, line := range lines {
		key := names[line.label]
		if key == "" {
			continue
		}
		if _, provided := explicit[key]; provided {
			continue
		}
		field := propertyByKey(t, key)
		if !literalField(t, field) {
			continue
		}
		value := line.value
		if value == "" {
			return nil, invalid("原稿中的属性缺少取值：" + field.Label)
		}
		values[key] = uniqueAppend(values[key], value)
	}
	return values, nil
}

func (p *publicationPlan) attributeInput(t *blueprint, s Snapshot, evidence map[string]string) (map[string]string, error) {
	fields, err := inputFields(s)
	if err != nil || t == nil || len(t.Properties) == 0 {
		return fields, err
	}
	anchor, lines := literalHeader(s)
	if len(lines) == 0 {
		return fields, nil
	}
	values, err := headerValues(t, p.schema.propertyLabels(t), lines, fields)
	if err != nil {
		return nil, err
	}
	for key, list := range values {
		fields[key] = packChoices(list)
		if evidence != nil {
			evidence[key] = s.ID + "@" + s.Cursor + "#" + anchor
		}
	}
	return fields, nil
}

func fieldReference(s Snapshot, key string, fromHeader map[string]string) string {
	if ref := fromHeader[key]; ref != "" {
		return ref
	}
	return s.ID + "@" + s.Cursor + "#" + s.fieldAnchor(key)
}
