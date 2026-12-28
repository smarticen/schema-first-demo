package migration

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// BackfillSQL runs after columns are added, renamed and widened, before
// constraints are installed. The planner selects this revision's targets
// and rejects dependencies between them, so update order is irrelevant.
func BackfillSQL(driver string, r *codegen.ResourceSpec, f codegen.ResourceField, previous map[string]Column, existing bool) (string, error) {
	quote := `"`
	switch driver {
	case "postgres", "sqlite":
	case "mysql":
		quote = "`"
	default:
		return "", fmt.Errorf("unsupported backfill driver %q", driver)
	}
	if r == nil || !codegen.ValidModelName(r.Table) || !backfillField(f) {
		return "", fmt.Errorf("invalid backfill table or column for %s", f.Name)
	}
	id := func(name string) string { return quote + name + quote }
	dest := id(f.Column.ColumnName)
	var expr string
	var err error
	switch v := f.Backfill.GetValue().(type) {
	case *v2.FieldBackfill_FromField:
		var source string
		source, err = backfillSource(r, f, previous, protowire.Number(v.FromField))
		expr = id(source)
	case *v2.FieldBackfill_Literal:
		expr, err = backfillLiteral(driver, f, v.Literal)
	default:
		err = fmt.Errorf("specify literal or from_field")
	}
	if err != nil {
		return "", fmt.Errorf("backfill %s.%s: %w", r.Table, f.Name, err)
	}
	sql := "UPDATE " + id(r.Table) + " SET " + dest + " = " + expr
	if existing {
		switch f.Kind {
		case "timestamp", "string":
			if driver == "mysql" {
				// A PAD SPACE collation can consider spaces equal to ''.
				sql += " WHERE OCTET_LENGTH(" + dest + ") = 0"
			} else {
				sql += " WHERE " + dest + " = ''"
			}
		case "bool":
			sql += " WHERE " + dest + " = FALSE"
		default:
			sql += " WHERE " + dest + " = 0"
		}
	}
	return sql + ";\n", nil
}

func backfillField(f codegen.ResourceField) bool {
	if f.Column == nil || !codegen.ValidModelName(f.Column.ColumnName) || f.Column.IsJSON || f.Column.SQLType != "" {
		return false
	}
	switch f.Column.ColumnName {
	case "id", "status", "created_at", "updated_at":
		return false
	}
	_, valid := codegen.NewResourceField(f.Name, f.Kind)
	return valid && (f.Reference == nil || f.Kind == "string" && codegen.ValidModelName(f.Reference.Table))
}

func backfillSource(r *codegen.ResourceSpec, f codegen.ResourceField, previous map[string]Column, n protowire.Number) (string, error) {
	if !n.IsValid() || n >= protowire.FirstReservedNumber && n <= protowire.LastReservedNumber || int32(n) == f.Number {
		return "", fmt.Errorf("invalid or self-referential from_field %d", n)
	}
	var prior Column
	for _, c := range previous {
		if c.Number == int32(n) {
			if prior.Number != 0 {
				return "", fmt.Errorf("ambiguous historical from_field %d", n)
			}
			prior = c
		}
	}
	var src *codegen.ResourceField
	for i := range r.Fields {
		if r.Fields[i].Number == int32(n) {
			if src != nil {
				return "", fmt.Errorf("ambiguous from_field %d", n)
			}
			src = &r.Fields[i]
		}
	}
	if prior.Number == 0 || src == nil || !backfillField(*src) || src.Column.ColumnName == f.Column.ColumnName {
		return "", fmt.Errorf("from_field %d must identify a surviving application field from the previous model", n)
	}
	// Copying to a different field number can widen float to double without
	// changing the original wire type.
	copyable := canWiden(src.Kind, f.Kind) || src.Kind == "float" && f.Kind == "double"
	if !canWiden(prior.Kind, src.Kind) || !copyable {
		return "", fmt.Errorf("cannot copy from_field %d (%s) into %s", n, src.Kind, f.Kind)
	}
	reference := func(field codegen.ResourceField) string {
		if field.Reference == nil {
			return ""
		}
		return field.Reference.Table
	}
	if prior.Reference != reference(f) || reference(*src) != reference(f) {
		return "", fmt.Errorf("from_field %d must have the same reference target", n)
	}
	if f.Required && !prior.Required {
		return "", fmt.Errorf("from_field %d was optional and may contain zero values, use a required source or literal", n)
	}
	return src.Column.ColumnName, nil
}

func backfillLiteral(driver string, f codegen.ResourceField, s string) (string, error) {
	if f.Column.Unique {
		return "", fmt.Errorf("a constant cannot populate a unique field, use from_field")
	}
	var expr string
	var err error
	switch f.Kind {
	case "string", "timestamp":
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return "", fmt.Errorf("expected UTF-8 text without NUL")
		}
		if f.Kind == "timestamp" {
			var ts timestamppb.Timestamp
			if err := protojson.Unmarshal([]byte(strconv.Quote(s)), &ts); err != nil {
				return "", fmt.Errorf("expected a protobuf timestamp in RFC3339 format")
			}
			s = ts.AsTime().UTC().Format(time.RFC3339Nano)
		}
		if f.Reference != nil && utf8.RuneCountInString(s) > 36 {
			return "", fmt.Errorf("reference exceeds 36 characters")
		}
		if driver == "mysql" && (len(s) > 65535 || f.Column.Index && utf8.RuneCountInString(s) > 768) {
			return "", fmt.Errorf("literal exceeds MySQL column capacity")
		}
		if s != "" || !f.Required {
			return backfillText(driver, s), nil
		}
	case "bool":
		if s == "false" || s == "true" {
			expr = strings.ToUpper(s)
		} else {
			return "", fmt.Errorf("expected true or false")
		}
	case "int32", "uint32", "int64", "uint64":
		bits := 64
		if strings.HasSuffix(f.Kind, "32") {
			bits = 32
		}
		var value int64
		if strings.HasPrefix(f.Kind, "u") {
			var unsigned uint64
			unsigned, err = strconv.ParseUint(s, 10, bits)
			// Both generated adapters store uint64 as signed BIGINT bits.
			value = int64(unsigned)
		} else {
			value, err = strconv.ParseInt(s, 10, bits)
		}
		expr = strconv.FormatInt(value, 10)
	case "float", "double":
		bits := 64
		if f.Kind == "float" {
			bits = 32
		}
		value, parseErr := strconv.ParseFloat(s, bits)
		mantissa, _, _ := strings.Cut(strings.ToLower(s), "e")
		if parseErr != nil || !json.Valid([]byte(s)) || value == 0 && strings.ContainsAny(mantissa, "123456789") {
			return "", fmt.Errorf("expected a finite decimal in %s range", f.Kind)
		}
		expr = strconv.FormatFloat(value, 'g', -1, 64)
	}
	if err != nil {
		return "", fmt.Errorf("expected a decimal integer in %s range", f.Kind)
	}
	if f.Required && (expr == "" || expr == "FALSE" || expr == "0" || expr == "-0") {
		return "", fmt.Errorf("a required field needs a nonzero literal")
	}
	return expr, nil
}

// Atlas SQL files cannot bind parameters. Encode text as bytes so SQL mode,
// quoting, delimiters and migration directives cannot affect its meaning.
func backfillText(driver string, value string) string {
	data := hex.EncodeToString([]byte(value))
	switch driver {
	case "mysql":
		return "CONVERT(X'" + data + "' USING utf8mb4)"
	case "postgres":
		return "convert_from(decode('" + data + "', 'hex'), 'UTF8')"
	default:
		return "CAST(X'" + data + "' AS TEXT)"
	}
}
