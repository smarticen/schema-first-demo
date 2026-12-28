package migration

import (
	"database/sql"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"

	_ "modernc.org/sqlite"
)

func literalField(kind, value string) codegen.ResourceField {
	f, _ := codegen.NewResourceField("value", kind)
	f.Number = 2
	f.Backfill = &v2.FieldBackfill{Value: &v2.FieldBackfill_Literal{Literal: value}}
	return f
}

func TestBackfillSQLite(t *testing.T) {
	const text = "北\\美'; DROP TABLE entries; --\n-- atlas:txmode none\n🙂"
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`CREATE TABLE entries ("value" TEXT NOT NULL, "from" TEXT NOT NULL);
		INSERT INTO entries VALUES ('', 'first'), ('handwritten', 'second'), (' ', 'third');`); err != nil {
		t.Fatal(err)
	}
	r := &codegen.ResourceSpec{Table: "entries"}
	f := literalField("string", text)
	for _, driver := range []string{"sqlite", "postgres", "mysql"} {
		stmt, err := BackfillSQL(driver, r, f, nil, true)
		if err != nil || strings.Contains(stmt, "DROP") || strings.Count(stmt, ";") != 1 || strings.Count(stmt, "\n") != 1 {
			t.Fatalf("%s unsafe statement: %q, %v", driver, stmt, err)
		}
		if driver == "sqlite" {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRow(`SELECT group_concat("value", '|') FROM entries`).Scan(&got); err != nil || got != want {
			t.Fatalf("rows: got %q, want %q (%v)", got, want, err)
		}
	}
	check(text + "|handwritten| ")
	source, _ := codegen.NewResourceField("renamed", "string")
	source.Number, source.Column.ColumnName = 1, "from"
	f.Backfill.Value = &v2.FieldBackfill_FromField{FromField: 1}
	r.Fields = []codegen.ResourceField{source, f}
	previous := map[string]Column{"old": {Number: 1, Column: "old_name", Kind: "string"}}
	stmt, err := BackfillSQL("sqlite", r, f, previous, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(stmt); err != nil {
		t.Fatal(err)
	}
	check("first|second|third")
}

func TestBackfillLiteralTypes(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, tt := range []struct {
		kind, value string
		want        any
	}{
		{"string", "你好", "你好"}, {"string", "", ""},
		{"timestamp", "2024-12-13T22:42:01.123456789-02:00", "2024-12-14T00:42:01.123456789Z"},
		{"timestamp", "0001-01-01T00:00:00Z", "0001-01-01T00:00:00Z"},
		{"int32", "-2147483648", int64(-2147483648)}, {"uint32", "4294967295", int64(4294967295)},
		{"int64", "-9223372036854775808", int64(-9223372036854775808)},
		{"uint64", "18446744073709551615", int64(-1)},
		{"float", "0.1", float64(float32(0.1))}, {"double", "2.125e-3", 0.002125},
		{"bool", "true", int64(1)}, {"bool", "false", int64(0)},
	} {
		t.Run(tt.kind+"/"+tt.value, func(t *testing.T) {
			expr, err := backfillLiteral("sqlite", literalField(tt.kind, tt.value), tt.value)
			if err != nil {
				t.Fatal(err)
			}
			var got any
			if err := db.QueryRow("SELECT " + expr).Scan(&got); err != nil || got != tt.want {
				t.Fatalf("got %v, want %v (%v)", got, tt.want, err)
			}
		})
	}
}

func TestBackfillInvalidLiteral(t *testing.T) {
	r := &codegen.ResourceSpec{Table: "entries"}
	for kind, values := range map[string][]string{
		"string": {"", "\x00", "\xff"}, "timestamp": {"", "0000-01-01T00:00:00Z", "2026-01-01T00:00:00.1234567891Z"},
		"int32": {"2147483648", "-2147483649", "0"}, "int64": {"9223372036854775808", "01; DROP TABLE entries"},
		"uint32": {"-1", "4294967296"}, "uint64": {"-1", "18446744073709551616", "0"},
		"float": {"1e45", "-0", "Inf", "1e-99"}, "double": {"NaN", "0x1p2", "1e500", "1e-500", "-0.0"},
		"bool": {"false", "TRUE", "1"},
	} {
		for _, s := range values {
			f := literalField(kind, s)
			f.Required = true
			if stmt, err := BackfillSQL("mysql", r, f, nil, false); err == nil || stmt != "" {
				t.Errorf("accepted invalid required %s literal %q", kind, s)
			}
		}
	}
	for _, change := range []func(*codegen.ResourceField){
		func(f *codegen.ResourceField) { f.Backfill = nil },
		func(f *codegen.ResourceField) { f.Backfill.Value = nil },
		func(f *codegen.ResourceField) { f.Column.Unique = true },
		func(f *codegen.ResourceField) { f.Column.Index = true },
		func(f *codegen.ResourceField) { f.Column.ColumnName = "bad`name" },
		func(f *codegen.ResourceField) { f.Reference = &codegen.ResourceReference{Table: "parents"} },
	} {
		f := literalField("string", strings.Repeat("字", 769))
		change(&f)
		if stmt, err := BackfillSQL("mysql", r, f, nil, false); err == nil || stmt != "" {
			t.Errorf("accepted invalid field: %s", stmt)
		}
	}
}

func TestBackfillFromField(t *testing.T) {
	for _, tc := range []struct {
		old, source, target string
		valid               bool
	}{
		{"int32", "int64", "int64", true}, {"uint32", "uint32", "uint64", true},
		{"float", "float", "double", true}, {"int64", "int64", "uint64", false},
		{"float", "double", "double", false}, {"int64", "int32", "int32", false},
	} {
		f := literalField(tc.target, "")
		f.Backfill.Value = &v2.FieldBackfill_FromField{FromField: 1}
		src, _ := codegen.NewResourceField("renamed", tc.source)
		src.Number, src.Column.ColumnName = 1, "from"
		previous := map[string]Column{"old": {Number: 1, Column: "old_name", Kind: tc.old}}
		r := &codegen.ResourceSpec{Table: "order", Fields: []codegen.ResourceField{src, f}}
		stmt, err := BackfillSQL("mysql", r, f, previous, true)
		if (err == nil) != tc.valid || tc.valid && stmt != "UPDATE `order` SET `value` = `from` WHERE `value` = 0;\n" {
			t.Errorf("%v: %q, %v", tc, stmt, err)
		}
	}
}

func TestBackfillReferenceSource(t *testing.T) {
	f := literalField("string", "")
	copy := &v2.FieldBackfill_FromField{FromField: 1}
	f.Backfill.Value = copy
	f.Required, f.Column.Unique = true, true
	f.Reference = &codegen.ResourceReference{Table: "parents"}
	source, _ := codegen.NewResourceField("renamed", "string")
	source.Number, source.Reference = 1, f.Reference
	r := &codegen.ResourceSpec{Table: "order", Fields: []codegen.ResourceField{source, f}}
	prior := Column{Number: 1, Kind: "string", Reference: "parents", Required: true}
	check := func(valid bool) {
		t.Helper()
		stmt, err := BackfillSQL("postgres", r, f, map[string]Column{"old": prior}, true)
		if (err == nil) != valid || valid && stmt != "UPDATE \"order\" SET \"value\" = \"renamed\" WHERE \"value\" = '';\n" {
			t.Fatalf("valid=%v: %s, %v", valid, stmt, err)
		}
	}
	check(true)
	for _, number := range []uint32{0, 2, 3, 19000, 1 << 29, 1<<32 - 1} {
		copy.FromField = number
		check(false)
	}
	copy.FromField = 1
	prior.Number = 0
	check(false)
	prior.Number, prior.Required = 1, false
	check(false)
	prior.Required, prior.Reference = true, "unrelated"
	check(false)
	prior.Reference, r.Fields[0].Reference = "parents", nil
	check(false)
	r.Fields = r.Fields[1:]
	check(false)
}
