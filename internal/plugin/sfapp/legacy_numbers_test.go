package sfapp

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/migration"
)

func unnumberedMeters() migration.Model {
	return migration.Model{Driver: "sqlite", Tables: map[string]map[string]migration.Column{
		"meters": {
			"label":   {Kind: "string", Column: "caption"},
			"reading": {Kind: "uint64", Column: "reading"},
		},
	}}
}

func numberedMeters() []*codegen.ResourceSpec {
	label, _ := codegen.NewResourceField("label", "string")
	label.Number, label.Column.ColumnName = 91, "caption"
	reading, _ := codegen.NewResourceField("reading", "uint64")
	reading.Number = 17
	return []*codegen.ResourceSpec{{
		Table: "meters", ResourceType: "test.example/Meter", Fields: []codegen.ResourceField{label, reading},
	}}
}

func TestRestoreLegacyFieldNumbers(t *testing.T) {
	const file = "models.proto"
	const source = `syntax = "proto3";
package model.v1;
import "google/api/resource.proto";
import "google/api/field_behavior.proto";
import "sf/arch/v2/arch.proto";
message Meter {
  option (google.api.resource) = {type: "test.example/Meter"};
  uint64 reading = 17;
  string label = 91 [(sf.arch.v2.field_contract).column = "caption"];
}
message Link {
  option (google.api.resource) = {type: "test.example/Link"};
  option (sf.arch.v2.type_contract).crud = {unique_together: ["first", "second"]};
  string first = 7 [(google.api.resource_reference).type = "test.example/Meter", (google.api.field_behavior) = REQUIRED];
  string second = 3 [(google.api.resource_reference).type = "test.example/Meter", (google.api.field_behavior) = REQUIRED];
}`
	fds, err := compileProtos(map[string]string{file: source}, []string{file})
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{GoModule: "example.com/meters"}
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		t.Fatal(err)
	}
	api, err := prepareAPI(gen, Config{GoModule: opts.GoModule, Models: []string{file}})
	if err != nil {
		t.Fatal(err)
	}
	state := projectStateFile{Version: 1, Target: "typescript", Files: map[string]string{}}
	previous := fstest.MapFS{}
	for name, source := range api.sources {
		path := "proto/api/" + name
		previous[path] = &fstest.MapFile{Data: []byte(source)}
		state.Files[path] = digest([]byte(source))
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	previous[projectState] = &fstest.MapFile{Data: raw}
	previous["proto/api/ignore.proto"] = &fstest.MapFile{Data: []byte("not a tracked protocol")}
	old := unnumberedMeters()
	old.Tables["links"] = map[string]migration.Column{
		"first":  {Column: "first", Kind: "string", Reference: "meters", Required: true},
		"second": {Column: "second", Kind: "string", Reference: "meters", Required: true},
	}
	resources := numberedMeters()
	field := &resources[0].Fields[0]
	field.Name, field.Column.ColumnName = "display", "display"
	if err := restoreFieldNumbers(previous, &old, resources); err != nil {
		t.Fatal(err)
	}
	if old.Resources["meters"] != "test.example/Meter" || old.Tables["meters"]["label"].Number != 91 ||
		old.Tables["links"]["first"].Number != 7 || !old.Tables["links"]["first"].Composite {
		t.Fatalf("failed to restore previous model: %+v", old)
	}
	next := migration.Project("sqlite", resources)
	plan, err := migration.Evolve(old, &next, resources)
	if err != nil || len(plan.Renames) != 1 || plan.Renames[0].Before != "caption" || plan.Renames[0].After != "display" ||
		len(next.Retired["test.example/Link"]) != 2 {
		t.Fatalf("expected rename and tombstones for removed table, got %+v %+v %v", plan, next, err)
	}
	bad := unnumberedMeters()
	bad.Tables["links"] = old.Tables["links"]
	bad.Tables["meters"]["reading"] = migration.Column{Kind: "int64", Column: "reading"}
	if err := restoreFieldNumbers(previous, &bad, resources); err == nil || !strings.Contains(err.Error(), "crud-model.json") {
		t.Fatalf("accepted changed logical type: %v", err)
	}
	previous["proto/api/meter/v1/meter.proto"].Data = []byte("edited")
	if err := restoreFieldNumbers(previous, &bad, resources); err == nil || !strings.Contains(err.Error(), "modified saved API") {
		t.Fatalf("trusted edited previous protocol: %v", err)
	}
}

func TestRestoreHandwrittenFieldNumbers(t *testing.T) {
	for _, change := range []string{"same", "alias", "rename", "extra", "type", "required", "missing"} {
		t.Run(change, func(t *testing.T) {
			old, resources := unnumberedMeters(), numberedMeters()
			r := resources[0]
			r.Fields[0].Backfill = &v2.FieldBackfill{Value: &v2.FieldBackfill_Literal{Literal: "new"}}
			switch change {
			case "alias":
				r.Fields[0].Column.ColumnName = "new_column"
			case "rename":
				r.Fields[0].Name = "title"
			case "extra":
				other, _ := codegen.NewResourceField("more", "string")
				other.Number = 92
				r.Fields = append(r.Fields, other)
			case "type":
				r.Fields[1].Kind = "int64"
			case "required":
				r.Fields[0].Required = true
			case "missing":
				r.Fields = r.Fields[:1]
			}
			err := restoreFieldNumbers(fstest.MapFS{}, &old, resources)
			if change != "same" {
				if err == nil || !strings.Contains(err.Error(), "original model") {
					t.Fatalf("ambiguous restoration: %v", err)
				}
				return
			}
			if err != nil || old.Tables["meters"]["label"].Number != 91 || old.Tables["meters"]["label"].Backfill {
				t.Fatalf("expected the new rule to remain pending, got %+v %v", old, err)
			}
		})
	}
}
