package codegen

import (
	"strings"
	"testing"
)

func TestSQLCAdapterScopes(t *testing.T) {
	model := &ProjectModel{GoModule: "example.org/books", Queries: map[string]SQLCQuery{
		"Find":  {Name: "Find", ParamType: "FindParams", Params: map[string]string{"Tenant": "string", "Owner": "string", "ID": "string"}, ResultType: "[]Record"},
		"Write": {Name: "Write", ParamType: "WriteParams", Params: map[string]string{"Tenant": "string", "Value": "any"}, ResultType: "sql.Result"},
		"Read":  {Name: "Read", ParamType: "ReadParams", Params: map[string]string{"Owner": "string", "AsOf": "time.Time"}, ResultType: "json.RawMessage"},
	}}
	render := func(primary, secondary string) string {
		t.Helper()
		data, err := decodeStructuredData([]byte("scopes: {primary: " + primary + ", secondary: " + secondary + "}"))
		if err != nil {
			t.Fatal(err)
		}
		model.Data = data
		_, body, err := renderProjectPreset("", CustomTemplate{Preset: sqlcPreset, Out: "gen/catalog"}, model)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(body)), " ")
	}
	for _, tc := range []struct{ primary, secondary, want string }{
		{"[Tenant, Owner]", "[Tenant, ID, Owner]", "Tenant: s.primary, ID: s.secondary, Owner: value,"},
		{"[Tenant, Owner]", "[Owner, ID]", "Tenant: s.primary, Owner: s.secondary, ID: value,"},
		{"[Owner, Tenant]", "[Owner, Tenant, ID]", "Owner: s.primary, Tenant: s.secondary, ID: value,"},
	} {
		got := render(tc.primary, tc.secondary)
		for _, want := range []string{
			tc.want, "value string) ([]queries.Record, error)", "value any) (sql.Result, error)",
			"value time.Time) (json.RawMessage, error)", "Tenant: string(s), Value: value,",
			`"context"`, `"database/sql"`, `"encoding/json"`, `"time"`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in %s", want, got)
			}
		}
	}
}

func TestSQLCAdapterNameConflicts(t *testing.T) {
	m := projectionModel(t)
	add := func(name string, fields ...string) {
		params := map[string]string{"ID": "int64"}
		for _, field := range fields {
			params[field] = "string"
		}
		m.Queries[name] = SQLCQuery{Name: name, ParamType: name + "Params", Params: params}
	}
	add("Owner", "Tenant")
	add("Find", "Tenant", "Owner")
	add("Move", "Tenant", "Owner", "Target")
	add("First", "Tenant", "OwnerAndBook")
	add("Second", "TenantAndOwner", "Book")
	add("Index", "ProjectBooks")
	for _, tc := range []struct{ config, conflict string }{
		{"scopes: {primary: [Tenant], secondary: [Owner]}", "Tenant.Owner"},
		{"scopes: {primary: [Tenant, TenantAndOwner], secondary: [OwnerAndBook, Book]}", "byTenantAndOwnerAndBook"},
		{"scopes: {primary: [ProjectBooks]}\nprojections: {Books: {rpc: app.Reader.Get, field: items, fields: {display_name: Name}}}", "ProjectBooks"},
	} {
		m.Data = mustAdapterData(t, tc.config)
		if _, _, err := renderProjectPreset("", CustomTemplate{Preset: sqlcPreset, Out: "gen/catalog"}, m); err == nil || !strings.Contains(err.Error(), tc.conflict) {
			t.Errorf("%s: expected %s conflict, got %v", tc.config, tc.conflict, err)
		}
	}
	// A named query alone can generate the same selector even without Find.
	delete(m.Queries, "Find")
	m.Data = mustAdapterData(t, "scopes: {primary: [Tenant, Organization], secondary: [Owner], named: [Move]}")
	ct := CustomTemplate{Preset: sqlcPreset, Out: "gen/catalog"}
	if _, _, err := renderProjectPreset("", ct, m); err == nil || !strings.Contains(err.Error(), "Tenant.Owner") {
		t.Fatalf("missing named selector conflict: %v", err)
	}
	// A query with the same name on a different receiver is legal.
	add("Owner", "Organization")
	_, body, err := renderProjectPreset("", ct, m)
	if err != nil || !strings.Contains(string(body), "(s Organization) Owner(") || !strings.Contains(string(body), "(id Tenant) Owner(") {
		t.Fatalf("distinct receivers: %v\n%s", err, body)
	}
}

func mustAdapterData(t *testing.T, config string) any {
	t.Helper()
	data, err := decodeStructuredData([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSQLCAdapterTypes(t *testing.T) {
	for _, tc := range []struct{ typ, want, pkg string }{
		{"", "", ""}, {"any", "any", ""}, {"[]byte", "[]byte", ""}, {"int64", "int64", ""},
		{"Row", "queries.Row", ""}, {"[]BookRow", "[]queries.BookRow", ""},
		{"sql.NullString", "sql.NullString", "database/sql"}, {"[]sql.NullInt64", "[]sql.NullInt64", "database/sql"},
		{"sql.RawBytes", "sql.RawBytes", "database/sql"}, {"sql.Result", "sql.Result", "database/sql"},
		{"time.Time", "time.Time", "time"}, {"json.RawMessage", "json.RawMessage", "encoding/json"},
	} {
		imports := map[string]bool{}
		got, err := adapterType(tc.typ, imports)
		if err != nil || got != tc.want || (tc.pkg != "" && !imports[tc.pkg]) || (tc.pkg == "" && len(imports) != 0) {
			t.Errorf("%q produced %q, %v, %v", tc.typ, got, imports, err)
		}
	}
	for _, bad := range []string{
		"len", "append", "[]make", "nil", "iota", "false", "comparable", "_", "row",
		"[]", "[][]Row", "*Row", "map[string]int", "sql.", "sql.private", "sql.Open",
		"sql.Invalid", "sql.Null", "sql.NullString.Bad", "time.Now", "json.Marshal", "pgtype.UUID",
	} {
		if got, err := adapterType(bad, map[string]bool{}); err == nil {
			t.Errorf("accepted %q as %q", bad, got)
		}
	}
}

func TestSQLCAdapterRejectsInvalidConfiguration(t *testing.T) {
	ct := CustomTemplate{Preset: sqlcPreset, Out: "gen/catalog"}
	query := SQLCQuery{Name: "Books", ParamType: "BooksParams", Params: map[string]string{"Tenant": "string", "ID": "int64"}, ResultType: "[]Record"}
	model := &ProjectModel{GoModule: "example.org/books", Queries: map[string]SQLCQuery{"Books": query}}
	for _, tc := range []struct{ input, want string }{
		{"{}", "expected scopes or projections"},
		{"scope: {}", "unknown sqlc adapter section"},
		{"scopes: null", "scopes.primary"},
		{"scopes: {primary: Tenant}", "nonempty list"},
		{"scopes: {primary: []}", "nonempty list"},
		{"scopes: {primary: [tenant]}", "invalid or repeated"},
		{"scopes: {primary: [Tenant, Tenant]}", "invalid or repeated"},
		{"scopes: {primary: [123]}", "invalid or repeated"},
		{"scopes: {primary: [Tenant], secondary: []}", "scopes.secondary"},
		{"scopes: {primary: [Tenant], extra: [ID]}", "accepts only"},
		{"scopes: {primary: [Tenant], secondary: [ID], extra: [Other]}", "accepts only"},
		{"scopes: {primary: [ID]}", "no sqlc query"},
	} {
		data, err := decodeStructuredData([]byte(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		model.Data = data
		if _, _, err = renderProjectPreset("", ct, model); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %s, got %v", tc.input, tc.want, err)
		}
	}
	model.Data = map[string]any{"scopes": map[string]any{"primary": []any{"Tenant"}}}
	for _, out := range []string{"gen/main", "gen/_", "gen/not-valid"} {
		if _, _, err := renderProjectPreset("", CustomTemplate{Preset: sqlcPreset, Out: out}, model); err == nil || !strings.Contains(err.Error(), "invalid adapter package") {
			t.Errorf("%s: %v", out, err)
		}
	}
	for _, bad := range []SQLCQuery{
		{Name: "Books", Params: map[string]string{"Tenant": "string", "ID": "len"}},
		{Name: "Books", Params: query.Params, ResultType: "sql.Open"},
	} {
		model.Queries["Books"] = bad
		if _, _, err := renderProjectPreset("", ct, model); err == nil || !strings.Contains(err.Error(), "Books: unsupported scoped sqlc type") {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}
