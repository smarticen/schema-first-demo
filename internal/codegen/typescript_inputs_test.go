package codegen

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTypeScriptTemplateMappingsAreNotGoBindings(t *testing.T) {
	imported := &descriptorpb.FileDescriptorProto{
		Name: proto.String("shared/v1/row.proto"), Syntax: proto.String("proto3"), Package: proto.String("shared.v1"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Row")}},
	}
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("store/v1/store.proto"), Syntax: proto.String("proto3"), Package: proto.String("store.v1"),
		Dependency: []string{imported.GetName()},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("StoreService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name: proto.String("Read"), InputType: proto.String(".shared.v1.Row"), OutputType: proto.String(".shared.v1.Row"),
			}},
		}},
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{imported, app}}
	opts := Options{
		IncludeFile:     func(path string) bool { return path == app.GetName() },
		DefaultLanguage: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT,
		GoModule:        "example.org/app",
	}
	if _, err := ParseDescriptors(opts, fds); err != nil {
		t.Fatal(err)
	}
	if imported.GetOptions().GetGoPackage() != "" {
		t.Fatal("modified an input descriptor")
	}
	opts.GoOnly = true
	if _, err := ParseDescriptors(opts, fds); err == nil || !strings.Contains(err.Error(), imported.GetName()) {
		t.Fatalf("expected a missing Go import for %s, got %v", imported.GetName(), err)
	}
	imported.Options = &descriptorpb.FileOptions{GoPackage: proto.String("example.org/shared/v1")}
	opts.DefaultLanguage = v2.TargetLanguage_TARGET_LANGUAGE_GO
	if _, err := ParseDescriptors(opts, fds); err != nil {
		t.Fatal(err)
	}
}
