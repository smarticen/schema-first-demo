package sftypescript

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestNodeImportedMessagesAndProtobufESNames(t *testing.T) {
	request := workerRequest(t, v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE, nil).Request
	file := request.ProtoFile[0]
	dep := &descriptorpb.FileDescriptorProto{
		Name: proto.String("shared/v1/event.proto"), Package: proto.String("shared.v1"), Syntax: proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/shared/v1")},
		MessageType: []*descriptorpb.DescriptorProto{
			file.MessageType[1], {Name: proto.String("Event_CommandSchema")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("OtherService")}},
	}
	file.MessageType = nil
	file.Dependency = []string{dep.GetName()}
	request.ProtoFile = []*descriptorpb.FileDescriptorProto{dep, file}
	cell := proto.GetExtension(file.Service[0].Options, v2.E_Cell).(*v2.CellOptions)
	cell.Ports[0].MessageType = "shared.v1.Event.Command"
	ref := proto.String(".shared.v1.Event.Command")
	svc := &descriptorpb.ServiceDescriptorProto{Name: proto.String("class")}
	for _, name := range []string{"Constructor", "ToString", "ValueOf", "Get_Item"} {
		svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{Name: &name, InputType: ref, OutputType: ref})
	}
	file.Service = append(file.Service, svc)
	build := func() (*protogen.Plugin, error) {
		gen, err := (protogen.Options{}).New(request)
		if err != nil {
			t.Fatal(err)
		}
		return gen, generate(gen, "", true)
	}
	gen, err := build()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range gen.Response().File {
		files[f.GetName()] = f.GetContent()
		if strings.Contains(f.GetContent(), "OtherService") {
			t.Fatal("generated a service from an imported file")
		}
	}
	for path, parts := range map[string][]string{
		"sdk.ts":                              {"class$ as service0"},
		"__sf_node/gen/cells.ts":              {"Event_CommandSchema$ as command0", "../../src/gen/shared/v1/event_pb.js"},
		"__sf_node/handlers/mesh.v1.class.ts": {"constructor$(", "toString$(", "valueOf$(", "get_Item("},
	} {
		for _, part := range parts {
			if !strings.Contains(files[path], part) {
				t.Fatalf("%s: missing %q in %s", path, part, files[path])
			}
		}
	}
	svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{
		Name: proto.String("get_Item"), InputType: ref, OutputType: ref,
	})
	if _, err := build(); err == nil || !strings.Contains(err.Error(), "both map") {
		t.Fatalf("expected method name collision, got %v", err)
	}
}
