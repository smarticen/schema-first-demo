package codegen

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func sqlSelectColumns(svc *ServiceModel) []string {
	cols := []string{"id"}
	for _, f := range svc.DomainFields() {
		cols = append(cols, f.ColumnName)
	}
	if svc.HasSoftDelete {
		cols = append(cols, "status")
	}
	cols = append(cols, "created_at", "updated_at")
	return cols
}

// Quote reserved identifiers consistently across sqlc, AIP lists and fixtures.
func sqlIdentifier(dialect, name string) string {
	switch dialect {
	case "mysql":
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	case "sqlite", "postgres":
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	default:
		return name
	}
}

func sqlQueryColumns(dialect string, svc *ServiceModel) []string {
	cols := sqlSelectColumns(svc)
	for i := range cols {
		cols[i] = sqlIdentifier(dialect, cols[i])
	}
	return cols
}

// SQLListColumn keeps the two independent AIP allowlists on one physical
// column. A column may be sortable without being a valid filter operand.
type SQLListColumn struct {
	*FieldModel
	FilterOnly, OrderOnly bool
}

func (s *ServiceModel) SQLListColumns() []SQLListColumn {
	var columns []SQLListColumn
	index := make(map[*FieldModel]int)
	for _, f := range s.FilterableFields() {
		index[f] = len(columns)
		columns = append(columns, SQLListColumn{FieldModel: f, FilterOnly: true})
	}
	for _, f := range s.SortableFields() {
		if i, ok := index[f]; ok {
			columns[i].FilterOnly = false
		} else {
			columns = append(columns, SQLListColumn{FieldModel: f, OrderOnly: true})
		}
	}
	return columns
}

func sqlIDType(dialect string) string {
	if dialect == "mysql" {
		return "VARCHAR(36)"
	}
	return "TEXT"
}

func sqlTimestampType(dialect string) string {
	if dialect == "mysql" {
		return "VARCHAR(64)"
	}
	return "TEXT"
}

func sqlIntType(dialect string) string {
	if dialect == "mysql" {
		return "INT"
	}
	return "INTEGER"
}

func sqlColumnDef(dialect string, f *FieldModel) string {
	if f.IsJSON {
		def := "'{}'"
		if f.IsList {
			def = "'[]'"
		}
		if dialect == "postgres" {
			return "JSONB NOT NULL DEFAULT " + def + "::jsonb"
		}
		if dialect == "mysql" {
			return "JSON NOT NULL"
		}
		return "TEXT NOT NULL DEFAULT " + def
	}
	if f.IsTimestamp {
		return sqlTimestampType(dialect) + " NOT NULL DEFAULT ''"
	}
	if f.IsBool {
		if dialect == "sqlite" {
			return "INTEGER NOT NULL DEFAULT 0"
		}
		return "BOOLEAN NOT NULL DEFAULT FALSE"
	}
	if f.IsEnum {
		return sqlIntType(dialect) + " NOT NULL DEFAULT 0"
	}
	switch f.Kind {
	case protoreflect.StringKind:
		if dialect == "mysql" {
			return "TEXT NOT NULL"
		}
		return "TEXT NOT NULL DEFAULT ''"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return sqlIntType(dialect) + " NOT NULL DEFAULT 0"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "BIGINT NOT NULL DEFAULT 0"
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		if dialect == "postgres" {
			return "DOUBLE PRECISION NOT NULL DEFAULT 0"
		}
		if dialect == "mysql" {
			return "DOUBLE NOT NULL DEFAULT 0"
		}
		return "REAL NOT NULL DEFAULT 0"
	default:
		return "TEXT NOT NULL DEFAULT ''"
	}
}

func sqlToDomainExpr(dialect string, f *FieldModel) string {
	if f.IsJSON {
		return lowerFirst(f.GoName) + "Val"
	}
	if f.IsTimestamp {
		return lowerFirst(f.GoName) + "Val"
	}
	if f.IsBool {
		if dialect == "sqlite" {
			return "po." + f.SQLGoName + " != 0"
		}
		return "po." + f.SQLGoName
	}
	if f.IsEnum {
		return "int32(po." + f.SQLGoName + ")"
	}
	switch f.Kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		if dialect == "sqlite" {
			return "int32(po." + f.SQLGoName + ")"
		}
		return "po." + f.SQLGoName
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32(po." + f.SQLGoName + ")"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64(po." + f.SQLGoName + ")"
	case protoreflect.FloatKind:
		if dialect == "sqlite" || dialect == "mysql" {
			return "float32(po." + f.SQLGoName + ")"
		}
		return "po." + f.SQLGoName
	default:
		return "po." + f.SQLGoName
	}
}

func domainToSQLExpr(dialect, varName string, f *FieldModel) string {
	if f.IsJSON {
		empty := `"{}"`
		if f.IsList {
			empty = `"[]"`
		}
		if dialect == "postgres" {
			return "encodeJSONBytes(" + varName + "." + f.GoName + ", " + empty + ")"
		}
		return "encodeJSONText(" + varName + "." + f.GoName + ", " + empty + ")"
	}
	if f.IsTimestamp {
		if f.IsCreatedAt || f.IsUpdatedAt {
			return varName + "." + f.GoName + ".UTC().Format(time.RFC3339Nano)"
		}
		return "encodeSQLTimestamp(" + varName + "." + f.GoName + ")"
	}
	if f.IsBool && dialect == "sqlite" {
		return lowerFirst(f.GoName) + "DB"
	}
	if f.IsEnum {
		if dialect == "sqlite" {
			return "int64(" + varName + "." + f.GoName + ")"
		}
		return varName + "." + f.GoName
	}
	switch f.Kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		if dialect == "sqlite" {
			return "int64(" + varName + "." + f.GoName + ")"
		}
		return varName + "." + f.GoName
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "int64(" + varName + "." + f.GoName + ")"
	case protoreflect.FloatKind:
		if dialect == "sqlite" || dialect == "mysql" {
			return "float64(" + varName + "." + f.GoName + ")"
		}
		return varName + "." + f.GoName
	default:
		return varName + "." + f.GoName
	}
}

func sampleBizValue(f *FieldModel, variant int) string {
	if f.IsJSON {
		switch f.JSONKind {
		case "string_slice":
			return fmt.Sprintf(`[]string{"sample-%s-%d"}`, f.ProtoName, variant)
		case "string_map":
			return fmt.Sprintf(`map[string]string{"k": "v%d"}`, variant)
		default:
			if f.IsList {
				return `json.RawMessage("[]")`
			}
			return fmt.Sprintf(`json.RawMessage("{\"v\":%d}")`, variant)
		}
	}
	if f.IsTimestamp {
		if f.IsCreatedAt || f.IsUpdatedAt {
			return "time.Now().UTC()"
		}
		return "new(time.Now().UTC())"
	}
	if f.IsBool {
		if variant == 1 {
			return "false"
		}
		return "true"
	}
	if f.IsEnum {
		return fmt.Sprintf("int32(%d)", variant)
	}
	switch f.Kind {
	case protoreflect.StringKind:
		return fmt.Sprintf("%q", fmt.Sprintf("sample-%s-%d", f.ProtoName, variant))
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return fmt.Sprintf("%d", variant*10)
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return fmt.Sprintf("%d.5", variant)
	default:
		return `""`
	}
}

func singularizeTable(t string) string {
	if strings.HasSuffix(t, "ies") && len(t) > 3 {
		return t[:len(t)-3] + "y"
	}
	if strings.HasSuffix(t, "s") && len(t) > 1 {
		return t[:len(t)-1]
	}
	return t
}
