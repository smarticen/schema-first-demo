package sfopts

import (
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestInspectFieldRequirements(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		optional, aip, ignore, required, nonZero bool
	}{
		{"implicit", false, false, false, true, true},
		{"explicit", true, false, false, true, false},
		{"ignored", false, false, true, false, false},
		{"independent_aip", true, true, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := new(descriptorpb.FieldOptions)
			rules := validate.FieldRules_builder{
				Required: proto.Bool(true), String: validate.StringRules_builder{MaxLen: proto.Uint64(0)}.Build(),
			}.Build()
			if tc.ignore {
				rules.SetIgnore(validate.Ignore_IGNORE_ALWAYS)
			}
			proto.SetExtension(opts, validate.E_Field, rules)
			// FileDescriptorSets can retain annotations as opaque extensions.
			raw, err := proto.Marshal(opts)
			if err != nil {
				t.Fatal(err)
			}
			opts = new(descriptorpb.FieldOptions)
			opts.ProtoReflect().SetUnknown(raw)
			if tc.aip {
				proto.SetExtension(opts, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
			}
			field := &descriptorpb.FieldDescriptorProto{Name: proto.String("marker"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: opts}
			msg := &descriptorpb.DescriptorProto{Name: proto.String("Reading"), Field: []*descriptorpb.FieldDescriptorProto{field}}
			if tc.optional {
				msg.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("_marker")}}
				field.OneofIndex, field.Proto3Optional = proto.Int32(0), proto.Bool(true)
			}
			file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
				Name: proto.String("reading.proto"), Syntax: proto.String("proto3"), MessageType: []*descriptorpb.DescriptorProto{msg},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			facts := InspectField(file.Messages().Get(0).Fields().Get(0))
			maximum := facts.StringLength.Max
			if facts.Required != tc.required || facts.NonZero != tc.nonZero || facts.HasPresence != tc.optional ||
				(maximum == nil) != tc.ignore || maximum != nil && *maximum != 0 {
				t.Fatalf("wrong projection: %+v", facts)
			}
		})
	}
}
