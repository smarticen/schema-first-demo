package semantics

import (
	"maps"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestReferencedTypes(t *testing.T) {
	structs := protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto)
	wrappers := protodesc.ToFileDescriptorProto(wrapperspb.File_google_protobuf_wrappers_proto)
	method := func(in, out string) []*descriptorpb.MethodDescriptorProto {
		return []*descriptorpb.MethodDescriptorProto{{
			Name: proto.String("Send"), InputType: proto.String(".google.protobuf." + in), OutputType: proto.String(".google.protobuf." + out),
		}}
	}
	private := new(descriptorpb.ServiceOptions)
	proto.SetExtension(private, v2.E_Cell, &v2.CellOptions{Internal: true})
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("app.proto"), Package: proto.String("app"), Syntax: proto.String("proto3"),
		Dependency: []string{structs.GetName(), wrappers.GetName()},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Local"), NestedType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Item"), Field: []*descriptorpb.FieldDescriptorProto{{
				Name: proto.String("flag"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.BoolValue"),
			}}},
		}}},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String("Public"), Method: method("StringValue", "Struct")},
			{Name: proto.String("Private"), Options: private, Method: method("BytesValue", "BytesValue")},
		},
	}
	s, err := Read(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{app, structs, wrappers}},
		goTarget, func(path string) bool { return path == "app.proto" })
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ReferencedTypes()
	if err != nil {
		t.Fatal(err)
	}
	// Struct -> FieldsEntry -> Value -> ListValue -> Value is recursive.
	// BytesValue is private and the other wrapper siblings are unused.
	want := map[string]bool{
		"google.protobuf.StringValue": true, "google.protobuf.BoolValue": true,
		"google.protobuf.Struct": true, "google.protobuf.Struct.FieldsEntry": true,
		"google.protobuf.Value": true, "google.protobuf.NullValue": true, "google.protobuf.ListValue": true,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("imported types %v, want %v", got, want)
	}
}

func TestReferencedWorkerTypes(t *testing.T) {
	wrappers := protodesc.ToFileDescriptorProto(wrapperspb.File_google_protobuf_wrappers_proto)
	worker := func(input, state string) *Service {
		cell := &v2.CellOptions{
			Ports:       []*v2.PortDeclaration{{MessageType: input, Direction: v2.PortDirection_PORT_DIRECTION_IN}},
			Concurrency: &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE},
		}
		if state != "" {
			cell.State = &v2.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE, StateMessage: state}
			cell.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER
		}
		cell.Internal = true
		opts := new(descriptorpb.ServiceOptions)
		proto.SetExtension(opts, v2.E_Cell, cell)
		c := readService(input+"Worker", &descriptorpb.ServiceDescriptorProto{Options: opts})
		c.LocalFile, c.Language = true, goTarget
		return c
	}
	s := &Source{
		Target: goTarget, Descriptors: &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{wrappers}},
		Cells:  []*Service{worker("google.protobuf.Int32Value", "google.protobuf.UInt32Value"), worker("google.protobuf.BoolValue", "")},
		Routes: []Route{{Stages: []Stage{{Input: "google.protobuf.FloatValue", Output: "google.protobuf.DoubleValue"}}}},
	}
	got, err := s.ReferencedTypes()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"google.protobuf.Int32Value": true, "google.protobuf.UInt32Value": true,
		"google.protobuf.BoolValue": true, "google.protobuf.FloatValue": true, "google.protobuf.DoubleValue": true,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("worker types %v, want %v", got, want)
	}
	s.Routes[0].Stages[0].Output = "unknown.Type"
	if _, err := s.ReferencedTypes(); err == nil {
		t.Fatal("missing worker DTO was ignored")
	}
}
