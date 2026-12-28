package sfcrud

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func resource(name string) *descriptorpb.DescriptorProto {
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String(name), Options: &descriptorpb.MessageOptions{},
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("title"), Number: proto.Int32(32),
			Type:    descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			Label:   descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Options: &descriptorpb.FieldOptions{},
		}},
	}
	proto.SetExtension(msg.Options, annotations.E_Resource, &annotations.ResourceDescriptor{Type: "demo.example.com/" + name})
	return msg
}

func relation(msg *descriptorpb.DescriptorProto, field, target string, required bool) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String(field), Number: proto.Int32(int32(len(msg.Field) + 32)),
		Type:    descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		Label:   descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Options: &descriptorpb.FieldOptions{},
	}
	proto.SetExtension(f.Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: "demo.example.com/" + target})
	if required {
		proto.SetExtension(f.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
	}
	msg.Field = append(msg.Field, f)
	return f
}

func request(t *testing.T, messages ...*descriptorpb.DescriptorProto) *protogen.Plugin {
	t.Helper()
	req := &pluginpb.CodeGeneratorRequest{}
	for _, msg := range messages {
		name := strings.ToLower(msg.GetName()) + ".proto"
		file := &descriptorpb.FileDescriptorProto{
			Name: proto.String(name), Syntax: proto.String("proto3"), Package: proto.String("demo.v1"),
			Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/demo")},
			MessageType: []*descriptorpb.DescriptorProto{msg},
		}
		req.ProtoFile = append(req.ProtoFile, file)
		req.FileToGenerate = append(req.FileToGenerate, name)
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

func TestMultiFileResourceGraph(t *testing.T) {
	book, shelf := resource("Book"), resource("Shelf")
	book.ReservedRange = []*descriptorpb.DescriptorProto_ReservedRange{{Start: proto.Int32(1), End: proto.Int32(6)}}
	book.Field[0].JsonName = proto.String("customTitle")
	relation(book, "parent_id", "Shelf", true)
	relation(shelf, "featured_id", "Book", false)
	relation(shelf, "other_id", "Shelf", false)
	proto.SetExtension(book.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{Title: "图书", DisplayField: "title"}})
	gen := request(t, book, shelf)
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}
	result := gen.Response()
	if len(result.File) != 4 || result.GetError() != "" {
		t.Fatal(result.GetError(), len(result.File))
	}
	for _, f := range result.File {
		if f.GetName() != "book/v1/book.proto" {
			continue
		}
		for _, want := range []string{"reserved 1 to 5;", "string title = 32", "customTitle", "图书", "string id = 10001", "demo.example.com/Shelf", "rpc ListBooks"} {
			if !strings.Contains(f.GetContent(), want) {
				t.Errorf("missing %q in book.proto", want)
			}
		}
		return
	}
	t.Fatal("missing book service")
}

func TestRejectInvalidResourceModels(t *testing.T) {
	type message = descriptorpb.DescriptorProto
	type field = descriptorpb.FieldDescriptorProto
	identity := func(m *message, value string) {
		proto.SetExtension(m.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{Identity: value}})
	}
	for _, tc := range []struct {
		name, want string
		change     func(*message, *message, *field)
	}{
		{"missing model type", "declare (google.api.resource).type", func(b, s *message, f *field) { proto.ClearExtension(b.Options, annotations.E_Resource) }},
		{"reserved tag", "reserved tag 10003", func(b, s *message, f *field) { f.Number = proto.Int32(10003) }},
		{"reserved name", "generated id field", func(b, s *message, f *field) { b.ReservedName = []string{"id"} }},
		{"bad type", "must match", func(b, s *message, f *field) {
			identity(b, "demo.example.com/Book")
			proto.SetExtension(b.Options, annotations.E_Resource, &annotations.ResourceDescriptor{Type: "demo.example.com/Other"})
		}},
		{"invalid identity", "invalid CRUD identity", func(b, s *message, f *field) {
			identity(b, "demo.example.com/old_book")
		}},
		{"duplicate identity", "duplicate CRUD identity", func(b, s *message, f *field) {
			identity(b, "demo.example.com/Entry")
			identity(s, "demo.example.com/Entry")
		}},
		{"identity occupies current type", "current resource type", func(b, s *message, f *field) {
			identity(b, "demo.example.com/Shelf")
			identity(s, "demo.example.com/Collection")
		}},
		{"historical identity as reference", "unknown local CRUD resource", func(b, s *message, f *field) {
			identity(s, "demo.example.com/Collection")
			proto.SetExtension(f.Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: "demo.example.com/Collection"})
		}},
		{"path pattern", "literal IDs", func(b, s *message, f *field) {
			proto.SetExtension(b.Options, annotations.E_Resource, &annotations.ResourceDescriptor{Type: "demo.example.com/Book", Pattern: []string{"books/{id}"}})
		}},
		{"unresolved", "unknown local CRUD resource", func(b, s *message, f *field) { relation(b, "other", "Unknown", false) }},
		{"foreign package", "unknown local CRUD resource", func(b, s *message, f *field) {
			proto.SetExtension(f.Options, annotations.E_ResourceReference, &annotations.ResourceReference{Type: "other.example.com/Shelf"})
		}},
		{"required loop", "required reference cycle", func(b, s *message, f *field) { relation(s, "featured_id", "Book", true) }},
		{"self loop", "required reference cycle", func(b, s *message, f *field) { relation(s, "parent_id", "Shelf", true) }},
		{"repeated IDs", "singular scalar", func(b, s *message, f *field) { f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum() }},
		{"numeric ID", "singular string ID", func(b, s *message, f *field) { f.Type = descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum() }},
		{"output ID", "writable", func(b, s *message, f *field) {
			proto.SetExtension(f.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_OUTPUT_ONLY})
		}},
		{"display ID", "non-reference", func(b, s *message, f *field) {
			proto.SetExtension(b.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{DisplayField: "parent_id"}})
		}},
		{"optional compound key", "distinct required", func(b, s *message, f *field) {
			relation(b, "other", "Shelf", false)
			proto.SetExtension(b.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{UniqueTogether: []string{"parent_id", "other"}}})
		}},
		{"duplicated compound key", "distinct required", func(b, s *message, f *field) {
			proto.SetExtension(b.Options, v2.E_TypeContract, &v2.TypeContractOptions{Crud: &v2.CrudOptions{UniqueTogether: []string{"parent_id", "parent_id"}}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, s := resource("Book"), resource("Shelf")
			f := relation(b, "parent_id", "Shelf", true)
			tc.change(b, s, f)
			gen := request(t, b, s)
			if err := Generate(gen, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
			if files := gen.Response().GetFile(); len(files) != 0 {
				t.Errorf("partial API emitted: %v", len(files))
			}
		})
	}
}
