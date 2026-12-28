package sfapp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/pluginpb"
)

// Only resources.proto is an authoring model. options.proto is an imported
// application extension. The ordinary RPC must survive the second link.
func mixedRequest(t *testing.T, modelPath, rpcPath string) *protogen.Plugin {
	t.Helper()
	sources := map[string]string{
		"options.proto": `syntax = "proto3";
package local.v1;
import "google/protobuf/descriptor.proto";
extend google.protobuf.FieldOptions { uint32 threshold = 53567; }`,
		modelPath: `syntax = "proto3";
package local.v1;
import "google/api/resource.proto";
import "options.proto";
import "sf/arch/v2/arch.proto";
option (sf.arch.v2.file_arch) = {
  roles: [
    { name: "observer", permissions: ["meter:read"] },
    { name: "supervisor", inherits: ["observer"] }
  ]
};
message Meter {
  option (google.api.resource) = {type: "test.example/Meter"};
  uint32 reading = 7 [(threshold) = 17];
}`,
		rpcPath: `syntax = "proto3";
package sync.v1;
message SyncRequest { string value = 1; }
message SyncResponse { bool ok = 1; }
service SyncService { rpc Sync(SyncRequest) returns (SyncResponse); }`,
	}
	roots := []string{modelPath, rpcPath}
	set, err := compileProtos(sources, roots)
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{
		DefaultLanguage: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
		IncludeFile:     func(name string) bool { return slices.Contains(roots, name) },
	}
	gen, err := opts.NewPlugin(set)
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

func TestMixedInputsAndApplicationExtension(t *testing.T) {
	const rpc = "sync/v1/sync.proto"
	gen := mixedRequest(t, "resources.proto", rpc)
	cfg := Config{GoModule: "example.com/instruments", Models: []string{"resources.proto"}}
	api, err := prepareAPI(gen, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(api.inputs, []string{"access/v1/roles.proto", "meter/v1/error_reason.proto", "meter/v1/meter.proto", rpc}) {
		t.Fatalf("wrong downstream roots: %v", api.inputs)
	}
	request, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{ProtoFile: api.set.File, FileToGenerate: api.inputs})
	if err != nil {
		t.Fatal(err)
	}
	if f := request.FilesByPath["options.proto"]; f == nil || f.Generate || f.GoImportPath != "example.com/instruments/api" {
		t.Fatalf("incorrect import mapping: %v", f)
	}
	if request.FilesByPath["resources.proto"] != nil {
		t.Fatal("model messages leaked into the public API")
	}
	var found bool
	for _, msg := range request.FilesByPath["meter/v1/meter.proto"].Proto.MessageType {
		for _, field := range msg.Field {
			if msg.GetName() == "Meter" && field.GetNumber() == 7 {
				proto.RangeExtensions(field.Options, func(ext protoreflect.ExtensionType, value any) bool {
					if ext.TypeDescriptor().FullName() == "local.v1.threshold" && value == uint32(17) {
						found = true
					}
					return true
				})
			}
		}
	}
	if !found {
		t.Fatal("the recompiled request lost the application extension")
	}
	plan, err := sftypescript.Prepare(request, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, "sqlite")
	if err != nil || len(plan.Resources) != 1 || len(plan.Arch.Cells) != 2 {
		t.Fatalf("expected one CRUD service and one plain RPC: %v", err)
	}
	if roles := plan.Arch.RoleSet.Roles; len(roles) != 2 || !slices.Equal(roles[1].EffectivePermissions, []string{"meter:read"}) {
		t.Fatalf("role model lost when linking generated and explicit services: %+v", roles)
	}
	// Without model=, leave even a resource-annotated DTO alone.
	plain, err := prepareAPI(gen, Config{GoModule: cfg.GoModule})
	if err != nil || len(plain.sources) != 0 || !slices.Equal(plain.inputs, []string{"resources.proto", rpc}) {
		t.Fatalf("implicit CRUD: %+v %v", plain, err)
	}
}

func TestSeparateModelAndAPIWithSameFileName(t *testing.T) {
	const model = "meter/v1/meter.proto"
	gen := mixedRequest(t, model, "sync/v1/sync.proto")
	api, err := prepareAPI(gen, Config{GoModule: "example.com/instruments", Models: []string{"meter/v1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(api.sources[model], "service MeterService") {
		t.Fatal("expected the model to be replaced by its generated service")
	}
}

func TestInvalidInputsProduceNoResponseFiles(t *testing.T) {
	for _, tc := range []struct {
		model, want string
	}{
		{"missing.proto", "did not match"},
		{"resources.proto", "conflicts"},
		{".", "expected proto3 resource messages"},
	} {
		gen := mixedRequest(t, "resources.proto", "meter/v1/meter.proto")
		err := Generate(gen, Config{Models: []string{tc.model}})
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(gen.Response().File) != 0 {
			t.Fatalf("model=%s: expected %s and no output, got %v", tc.model, tc.want, err)
		}
	}
}

func TestRejectInvalidPluginOutputs(t *testing.T) {
	root := t.TempDir()
	out := func(name string) error {
		return writeFiles(root, "src", &pluginpb.CodeGeneratorResponse{
			File: []*pluginpb.CodeGeneratorResponse_File{{Name: proto.String(name), Content: proto.String("original")}},
		})
	}
	for _, name := range []string{"", ".", "../other", "/absolute", "C:/outside", "a//b", `a\..\b`} {
		if err := out(name); err == nil {
			t.Errorf("accepted invalid output path %q", name)
		}
	}
	if err := out("client.ts"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(root, "src/client.ts", []byte("duplicate")); err == nil {
		t.Fatal("overwrote output from another generator")
	}
	if data, err := os.ReadFile(filepath.Join(root, "src", "client.ts")); err != nil || string(data) != "original" {
		t.Fatal("duplicate output modified the first file")
	}
}
