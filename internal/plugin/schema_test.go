package plugin_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	contracts "schema-first-demo/proto"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Build wire data with the producer's actual declarations, rather than
// mutating only the descriptor metadata after serialization. These are legal
// Protobuf schemas, but their meaning is not the one compiled into sf.
func TestIncompatibleOptionSchemas(t *testing.T) {
	if _, err := exec.LookPath("protoc"); err != nil {
		t.Skip("requires protoc")
	}
	src, err := contracts.FS.ReadFile("sf/arch/v2/arch.proto")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, replacement, want string }{
		{"file_arch = 51003;", "file_arch = 61003;", "sf.arch.v2.file_arch"},
		{"channels = 3;", "channels = 73;", "sf.arch.v2.TopologySpec.channels"},
		{"uint32 parallelism = 7;", "uint64 parallelism = 7;", "sf.arch.v2.ConcurrencySpec.parallelism"},
		{"WIRE_TRANSPORT_GRPC = 3;", "WIRE_TRANSPORT_GRPC = 73;", "WIRE_TRANSPORT_GRPC"},
		{"schema-first-demo/gen/go", "example.org/project/api", ""},
	} {
		t.Run(tc.old, func(t *testing.T) {
			if strings.Count(string(src), tc.old) != 1 {
				t.Fatalf("unexpected mutation: %s", tc.old)
			}
			dir := t.TempDir()
			put(t, dir, "schema.proto", strings.Replace(string(src), tc.old, tc.replacement, 1))
			put(t, dir, "app.proto", `syntax = "proto3";
package fixture.v1;
import "schema.proto";
option go_package = "example.org/service";
option (sf.arch.v2.file_arch) = {manifest: {topology: {channels: [{
    id: "call"
    src: {cell: "fixture.v1.Reader" port: "read"}
    dst: {cell: "fixture.v1.Writer" port: "write"}
    interaction: INTERACTION_KIND_SYNC_RPC
    transport: WIRE_TRANSPORT_GRPC
}]}}};
service Reader {}
service Writer {}
`)
			checkProducerSchema(t, dir, tc.want)
		})
	}
}

// No google.api.http annotation appears here. Reading the global extension
// by number alone would classify Write as GET and disable cache invalidation.
func TestForeignOptionNumbers(t *testing.T) {
	if _, err := exec.LookPath("protoc"); err != nil {
		t.Skip("requires protoc")
	}
	src, err := contracts.FS.ReadFile("sf/arch/v2/arch.proto")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ decl, field, method, want string }{
		{"extend google.protobuf.MethodOptions { Badge badge = 72295728; }", "", `option (badge) = { label: "/audit" };`, "google.api.http"},
		{"extend google.protobuf.FieldOptions { repeated int32 marks = 1052; }", "[(marks) = 2]", "", "google.api.field_behavior"},
		{"extend google.protobuf.FieldOptions { Badge badge = 1159; }", `[(badge).label = "label"]`, "", "buf.validate.field"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir := t.TempDir()
			put(t, dir, "schema.proto", string(src))
			put(t, dir, "app.proto", `syntax = "proto3";
package fixture.v1;
import "schema.proto";
import "google/protobuf/descriptor.proto";
option go_package = "example.org/service";
message Badge { string label = 2; }
`+tc.decl+`
message Data { string text = 1 `+tc.field+`; }
service StorageService {
  rpc Lookup(Data) returns (Data) {
    option (sf.arch.v2.port) = { policy: { cache: { ttl_seconds: 60 } } };
  }
  rpc Write(Data) returns (Data) { `+tc.method+` }
}`)
			checkProducerSchema(t, dir, tc.want)
		})
	}
}

func checkProducerSchema(t *testing.T, dir, want string) {
	t.Helper()
	cmd := exec.Command("protoc", "-I.", "--include_imports", "--descriptor_set_out=app.binpb", "app.proto")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile producer schema: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "app.binpb"))
	if err != nil {
		t.Fatal(err)
	}
	var fds descriptorpb.FileDescriptorSet
	// Forward a foreign producer's option payload untouched. The harness
	// links Protovalidate too, but only the plugin under test may interpret
	// those tags. Keep the compatible in-process projection typed below.
	var decode proto.UnmarshalOptions
	if want != "" {
		decode.Resolver = new(protoregistry.Types)
	}
	if err = decode.Unmarshal(raw, &fds); err != nil {
		t.Fatal(err)
	}
	if want == "" {
		arch, err := archir.BuildForInputs(&fds, v2.TargetLanguage_TARGET_LANGUAGE_GO, func(path string) bool { return path == "app.proto" })
		if err != nil {
			t.Fatal(err)
		}
		if len(arch.Channels) != 1 {
			t.Fatalf("compatible package override lost the edge: got %d channels", len(arch.Channels))
		}
		return
	}
	for _, name := range pluginNames {
		param := ""
		switch name {
		case "template":
			param = "dir=" + dir
		case "go":
			param = "go_module=example.org/app"
		}
		data, err := proto.Marshal(&pluginpb.CodeGeneratorRequest{
			FileToGenerate: []string{"app.proto"}, ProtoFile: fds.File, Parameter: &param,
		})
		if err != nil {
			t.Fatal(err)
		}
		plugin := exec.Command(executable(name))
		plugin.Stdin = bytes.NewReader(data)
		var res pluginpb.CodeGeneratorResponse
		if err := proto.Unmarshal(invoke(t, name, plugin), &res); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.GetError(), want) || len(res.File) != 0 {
			t.Fatalf("%s: expected %s, got %s (%d files)", name, want, res.GetError(), len(res.File))
		}
	}
}

func TestUnknownModelPayload(t *testing.T) {
	unknown := protowire.AppendBytes(protowire.AppendTag(nil, 73, protowire.BytesType), []byte("abc"))
	topo := new(v2.TopologySpec)
	topo.ProtoReflect().SetUnknown(unknown)
	opts := new(descriptorpb.FileOptions)
	proto.SetExtension(opts, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{Topology: topo}})
	input := &descriptorpb.FileDescriptorProto{Name: proto.String("test.proto"), Options: opts}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{input}}
	if _, err := archir.Build(fds); err == nil || !strings.Contains(err.Error(), "unsupported field 73 in sf.arch.v2.TopologySpec") {
		t.Fatalf("unrecognized topology accepted: %v", err)
	}
	topo.ProtoReflect().SetUnknown(nil)
	opts.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 99991, protowire.BytesType), []byte("unrelated")))
	if _, err := archir.Build(fds); err == nil || !strings.Contains(err.Error(), "undeclared extension 99991 of google.protobuf.FileOptions") {
		t.Fatalf("undeclared file option accepted: %v", err)
	}
}
