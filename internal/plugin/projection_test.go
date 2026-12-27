package plugin_test

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/plugin"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// A DTO-only input does not affect the graph. A generator that checks
// service roots alone cannot detect a loss of ownership here.
func TestProjectionInputOwnership(t *testing.T) {
	fd := &descriptorpb.FileDescriptorProto{
		Name: proto.String("item.proto"), Syntax: proto.String("proto3"), Package: proto.String("catalog.v1"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.org/catalog/v1")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Item")}},
	}
	req := &pluginpb.CodeGeneratorRequest{FileToGenerate: []string{"item.proto"}, ProtoFile: []*descriptorpb.FileDescriptorProto{fd}}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	lang := v2.TargetLanguage_TARGET_LANGUAGE_GO
	model, err := plugin.Architecture(gen, lang)
	if err != nil {
		t.Fatal(err)
	}
	for _, inputs := range [][]string{nil, {"missing.proto"}, {"item.proto", "item.proto"}} {
		gen.Request.FileToGenerate = inputs
		if err := plugin.ValidateSchemas(gen); err == nil || !strings.Contains(err.Error(), "FileToGenerate") {
			t.Fatalf("annotation plugin accepted changed request %v: %v", inputs, err)
		}
		if err := plugin.ValidateProjection(gen, model, lang); err == nil || !strings.Contains(err.Error(), "FileToGenerate") {
			t.Fatalf("accepted changed request %v: %v", inputs, err)
		}
	}
	gen.Request.FileToGenerate = []string{"item.proto"}
	gen.Files[0].Generate = false
	if err := plugin.ValidateSchemas(gen); err == nil {
		t.Fatal("annotation plugin accepted lost DTO ownership")
	}
	if err := plugin.ValidateProjection(gen, model, lang); err == nil {
		t.Fatal("accepted lost DTO ownership")
	}
}
