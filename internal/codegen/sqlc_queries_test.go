package codegen

import (
	"reflect"
	"strings"
	"testing"
	"text/template"
)

func TestScopedQueriesTemplate(t *testing.T) {
	list := SQLCQuery{Name: "Find", ParamType: "FindParams",
		Params:     map[string]string{"Tenant": "string", "Owner": "string", "ID": "string"},
		ResultType: "[]Record", ResultFields: map[string]string{"Total": "int64"}}
	model := &ProjectModel{Queries: map[string]SQLCQuery{
		"Find":  list,
		"Write": {Name: "Write", Params: map[string]string{"Tenant": "string", "Payload": "[]byte"}},
		"Drop":  {Name: "Drop", Params: map[string]string{"Tenant": "string", "ID": "string"}},
		"Read":  {Name: "Read", Params: map[string]string{"Tenant": "int64", "Owner": "string"}},
		"Patch": {Name: "Patch", Params: map[string]string{"Tenant": "string", "ID": "sql.NullString", "Owner": "string"}},
	}}
	const src = `{{range $key, $groups := .ScopedQueries "Tenant Owner" "Tenant ID Owner"}}
{{- range $sub, $queries := $groups}}{{range $queries}}
{{- $key}}/{{$sub}}:{{.Name}}({{.ValueField}} {{.ValueType}}){{if .ResultFields}} {{.ResultType}} {{.ResultFields.Total}}{{end}};
{{end}}{{end}}{{end}}`
	tpl, err := template.New("scopes").Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, model); err != nil {
		t.Fatal(err)
	}
	const want = `Owner/:Read(Tenant int64);
Tenant/:Drop(ID string);
Tenant/:Write(Payload []byte);
Tenant/ID:Find(Owner string) []Record int64;
Tenant/Owner:Patch(ID sql.NullString);
`
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	got := model.ScopedQueries("Owner Tenant", "Tenant ID")["Owner"]["Tenant"]
	if len(got) != 2 || !reflect.DeepEqual(got[0].SQLCQuery, list) || got[0].ValueField != "ID" {
		t.Fatalf("unexpected reversed key precedence or lost signature: %+v", got)
	}
}

func TestScopedQueriesRequireOneRemainingField(t *testing.T) {
	model := &ProjectModel{Queries: map[string]SQLCQuery{
		"Scalar":         {ParamType: "string"},
		"Single":         {Params: map[string]string{"Tenant": "string"}},
		"Large":          {Params: map[string]string{"Tenant": "string", "ID": "string", "A": "string", "B": "string"}},
		"NoPrimary":      {Params: map[string]string{"Other": "string", "ID": "string"}},
		"WrongPrimary":   {Params: map[string]string{"Tenant": "int64", "ID": "string"}},
		"NoSecondary":    {Params: map[string]string{"Tenant": "string", "A": "string", "B": "string"}},
		"WrongSecondary": {Params: map[string]string{"Tenant": "string", "ID": "[]byte", "A": "string"}},
	}}
	if got := model.ScopedQueries("Tenant", "Tenant ID"); len(got) != 0 {
		t.Fatalf("unsupported parameter shapes selected: %+v", got)
	}
}
