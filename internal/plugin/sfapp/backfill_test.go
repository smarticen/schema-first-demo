package sfapp

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/proto"
)

// Cross both descriptor boundaries: authoring model -> expanded source ->
// Go and Node plans. Field order, field number and physical name are distinct.
func TestBackfillProjectionAcrossPlugins(t *testing.T) {
	const file = "meters.proto"
	const source = `syntax = "proto3";
package model.v1;
import "google/api/resource.proto";
import "google/protobuf/timestamp.proto";
import "sf/arch/v2/arch.proto";
message Meter {
  option (google.api.resource) = {type: "test.example/Meter"};
  reserved 2 to 4;
  reserved "retired";
  string label = 91 [(sf.arch.v2.field_contract).backfill.literal = ""];
  uint64 reading = 17 [(sf.arch.v2.field_contract) = {column:"last_reading", backfill:{from_field:42}}];
  uint64 previous = 42;
  google.protobuf.Timestamp measured = 11 [(sf.arch.v2.field_contract).backfill.literal = "2025-01-01T00:00:00Z"];
}`
	fds, err := compileProtos(map[string]string{file: source}, []string{file})
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{GoModule: "example.com/meters", DB: "sqlite"}
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		t.Fatal(err)
	}
	api, err := prepareAPI(gen, Config{GoModule: opts.GoModule, Models: []string{file}})
	if err != nil {
		t.Fatal(err)
	}
	goPlan, err := sfgo.Prepare(opts, api.set)
	if err != nil {
		t.Fatal(err)
	}
	request, err := opts.NewPlugin(api.set)
	if err != nil {
		t.Fatal(err)
	}
	meter := request.FilesByPath["meter/v1/meter.proto"].Desc.Messages().ByName("Meter")
	if !meter.ReservedNames().Has("retired") || !meter.ReservedRanges().Has(2) || !meter.ReservedRanges().Has(4) || meter.ReservedRanges().Has(5) {
		t.Fatal("reserved names or numbers changed in the expanded contract")
	}
	node, err := sftypescript.Prepare(request, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	want := map[int32]struct {
		name, kind, column string
		backfill           *v2.FieldBackfill
	}{
		91: {"label", "string", "label", &v2.FieldBackfill{Value: &v2.FieldBackfill_Literal{Literal: ""}}},
		17: {"reading", "uint64", "last_reading", &v2.FieldBackfill{Value: &v2.FieldBackfill_FromField{FromField: 42}}},
		42: {"previous", "uint64", "previous", nil},
		11: {"measured", "timestamp", "measured", &v2.FieldBackfill{Value: &v2.FieldBackfill_Literal{Literal: "2025-01-01T00:00:00Z"}}},
	}
	for target, resources := range map[string][]*codegen.ResourceSpec{"go": goPlan.Storage, "typescript": node.Resources} {
		if len(resources) != 1 || len(resources[0].Fields) != len(want) {
			t.Fatalf("%s: missing field projections", target)
		}
		for _, field := range resources[0].Fields {
			w := want[field.Number]
			if field.Name != w.name || field.Kind != w.kind || field.Column.ColumnName != w.column || !proto.Equal(field.Backfill, w.backfill) {
				t.Fatalf("%s: changed %s at tag %d, got %s %v", target, field.Name, field.Number, field.Kind, field.Backfill)
			}
		}
	}
}

func TestInvalidBackfillSource(t *testing.T) {
	const file = "invalid.proto"
	for _, option := range []string{"", "from_field: 0", "from_field: 3", "from_field: 8", "from_field: 9", "from_field: 4294967295"} {
		src := `syntax = "proto3";
package model.v1;
import "sf/arch/v2/arch.proto";
message Record {
  string id = 3;
  string target = 8 [(sf.arch.v2.field_contract).backfill = {` + option + `}];
}`
		fds, err := compileProtos(map[string]string{file: src}, []string{file})
		if err != nil {
			t.Fatal(err)
		}
		gen, err := (codegen.Options{GoModule: "example.com/app"}).NewPlugin(fds)
		if err != nil {
			t.Fatal(err)
		}
		field := gen.FilesByPath[file].Desc.Messages().ByName("Record").Fields().ByName("target")
		if _, err := codegen.ProjectResourceField(field); err == nil || !strings.Contains(err.Error(), "backfill") {
			t.Fatalf("expected backfill rejection for {%s}, got %v", option, err)
		}
	}
}
