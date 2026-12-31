package sftopology

import (
	"slices"
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestFieldConstraintsRespectPresenceAndUnits(t *testing.T) {
	stringField := func(name string, n int32, rules *validate.FieldRules) *descriptorpb.FieldDescriptorProto {
		opts := new(descriptorpb.FieldOptions)
		proto.SetExtension(opts, validate.E_Field, rules)
		return &descriptorpb.FieldDescriptorProto{Name: &name, Number: &n, Options: opts, Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()}
	}
	title := stringField("book_title", 1, validate.FieldRules_builder{
		String: validate.StringRules_builder{MinLen: proto.Uint64(0), MaxBytes: proto.Uint64(40), Pattern: proto.String("private")}.Build(),
		Ignore: validate.Ignore_IGNORE_IF_ZERO_VALUE.Enum(),
	}.Build())
	title.JsonName = proto.String("caption")
	proto.SetExtension(title.Options, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
	tags := stringField("tags", 2, validate.FieldRules_builder{
		Repeated: validate.RepeatedRules_builder{Unique: proto.Bool(true), MaxItems: proto.Uint64(5)}.Build(),
	}.Build())
	tags.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	skip := stringField("disabled", 3, validate.FieldRules_builder{Ignore: validate.Ignore_IGNORE_ALWAYS.Enum(), String: validate.StringRules_builder{MaxLen: proto.Uint64(42)}.Build()}.Build())
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("book.proto"), Syntax: proto.String("proto3"), MessageType: []*descriptorpb.DescriptorProto{
		{Name: proto.String("Book"), Field: []*descriptorpb.FieldDescriptorProto{title, tags, skip}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := sfRichFields(file.Messages().Get(0))
	if !got[0].Required || got[0].JSONName != "caption" || !slices.Equal(got[0].Constraints, []string{"string.min_len=0", "string.max_bytes=40", "IGNORE_IF_ZERO_VALUE"}) ||
		!slices.Equal(got[1].Constraints, []string{"repeated.max_items=5", "repeated.unique"}) || len(got[2].Constraints) != 0 {
		t.Fatalf("%+v", got)
	}
}
