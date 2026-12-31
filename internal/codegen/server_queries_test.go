package codegen

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestServerQueryProjection(t *testing.T) {
	id := &FieldModel{ProtoName: "id", ColumnName: "id", IsID: true, IsSupported: true, AIPColKind: "aipColString"}
	name := &FieldModel{ProtoName: "name", ColumnName: "group", GoName: "Name", SQLGoName: "Group",
		Kind: protoreflect.StringKind, IsSupported: true, Filterable: true, AIPColKind: "aipColString"}
	price := &FieldModel{ProtoName: "price", ColumnName: "order", GoName: "Price", SQLGoName: "Order",
		Kind: protoreflect.FloatKind, IsSupported: true, Sortable: true, AIPColKind: "aipColFloat"}
	svc := &ServiceModel{
		Resource: "Sample", ResourcePlural: "Samples", TableName: "groups", HasUpdateMask: true,
		Meta: map[string]string{"sf.starter": "crud"}, HasSoftDelete: true,
		ResourceMsg: &MessageModel{Fields: []*FieldModel{id, name, price}},
	}
	for _, tc := range []struct{ db, delimiter, placeholder, status, read, write string }{
		{"postgres", "\"", "$1", "int16", "po.Order", "item.Price"},
		{"mysql", "`", "?", "int16", "float32(po.Order)", "float64(item.Price)"},
		{"sqlite", "\"", "?", "int64", "float32(po.Order)", "float64(item.Price)"},
	} {
		t.Run(tc.db, func(t *testing.T) {
			render := func(template string) string {
				t.Helper()
				ctx := serviceRenderCtx{&ProjectModel{GoModule: "example.org/app", DB: tc.db}, svc, tc.db}
				text, err := RenderTemplate("", template, ctx)
				if err != nil {
					t.Fatal(err)
				}
				return string(text)
			}
			query, repo := render("sql/sql_queries.sql.tmpl"), render("go/data.go.tmpl")
			for _, col := range []string{"groups", "group", "order"} {
				if !strings.Contains(query, tc.delimiter+col+tc.delimiter) {
					t.Errorf("unquoted identifier %q in %s", col, query)
				}
			}
			if !strings.Contains(query, "WHERE id = "+tc.placeholder) {
				t.Errorf("missing placeholder in %s", query)
			}
			locked := tc.db != "sqlite"
			if strings.Contains(query, "FOR UPDATE") != locked || strings.Contains(repo, ".GetSampleForUpdate(") != locked {
				t.Fatal("locking query and generated repository must agree on the database")
			}
			for _, expr := range []string{"Status: " + tc.status + "(biz.SampleStatusActive)", "Price: " + tc.read, "Order: " + tc.write,
				"Kind: aipColString, FilterOnly: true", "Kind: aipColFloat, OrderOnly: true"} {
				if !strings.Contains(repo, expr) {
					t.Errorf("repository missing %s", expr)
				}
			}
		})
	}
}

func TestSQLListColumnsPreserveImplicitDefaults(t *testing.T) {
	field := &FieldModel{ProtoName: "cost", IsSupported: true}
	svc := &ServiceModel{ResourceMsg: &MessageModel{Fields: []*FieldModel{field}}}
	cols := svc.SQLListColumns()
	if len(cols) != 1 || cols[0].OrderOnly || cols[0].FilterOnly || cols[0].FieldModel != field {
		t.Fatalf("the default column should support both sorting and filtering: %+v", cols)
	}
}
