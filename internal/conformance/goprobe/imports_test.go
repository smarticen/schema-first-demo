package goprobe

import (
	"testing"

	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestCompiledImportedTypes(t *testing.T) {
	fd := protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto)
	fd.MessageType = append(fd.MessageType, &descriptorpb.DescriptorProto{Name: proto.String("PrivateSibling")})
	src := &semantics.Source{Descriptors: &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fd}}}
	refs := map[string]bool{
		"google.protobuf.Struct": true, "google.protobuf.Struct.FieldsEntry": true,
		"google.protobuf.Value": true, "google.protobuf.NullValue": true, "google.protobuf.ListValue": true,
	}
	if err := new(observation).checkImports(src, refs); err == nil {
		t.Fatal("accepted missing runtime dependency")
	}
	for _, tc := range []struct {
		name   string
		change func(*descriptorpb.FileDescriptorProto)
	}{
		{"original", nil},
		{"scalar kind", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType[1].Field[2].Type = descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum()
		}},
		{"map key", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType[0].NestedType[0].Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
		}},
		{"enum", func(f *descriptorpb.FileDescriptorProto) {
			f.EnumType[0].Value[0].Name = proto.String("OTHER")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actual := protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto)
			if tc.change != nil {
				tc.change(actual)
			}
			wire, err := proto.Marshal(actual)
			if err != nil {
				t.Fatal(err)
			}
			obs := observation{Imports: map[string][]byte{actual.GetName(): wire}}
			err = obs.checkImports(src, refs)
			if tc.change != nil {
				if err == nil {
					t.Fatal("accepted changed imported type")
				}
				return
			}
			if err != nil || len(obs.descriptors) != 1 || !proto.Equal(obs.descriptors[0], actual) {
				t.Fatalf("expected the complete observed file, got %v", err)
			}
			// A layout may already include the import under api/. Do not
			// duplicate it in the evidence handed to the proof checker.
			if err = obs.checkImports(src, refs); err != nil || len(obs.descriptors) != 1 {
				t.Fatalf("duplicate dependency: %v", err)
			}
		})
	}
}
