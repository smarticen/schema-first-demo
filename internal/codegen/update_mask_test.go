package codegen

import (
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestMaskedResourcePreservesOtherRequiredChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"plain", ""}, {"flat", "article"}, {"reversed", "article"},
		{"nested", ""}, {"extra envelope field", ""}, {"wrong mask type", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds := syntheticArticleFDS()
			file := fds.File[len(fds.File)-1]
			var resource, input *descriptorpb.DescriptorProto
			for _, msg := range file.MessageType {
				switch msg.GetName() {
				case "Article":
					resource = msg
				case "UpdateArticleRequest":
					input = msg
				}
			}
			if tc.name != "plain" {
				required := new(descriptorpb.FieldOptions)
				proto.SetExtension(required, annotations.E_FieldBehavior, []annotations.FieldBehavior{annotations.FieldBehavior_REQUIRED})
				resource.Field[1].Options = required
			}
			switch tc.name {
			case "reversed":
				input.Field[0], input.Field[1] = input.Field[1], input.Field[0]
			case "nested":
				resource.Field = append(resource.Field, &descriptorpb.FieldDescriptorProto{
					Name: proto.String("details"), Number: proto.Int32(10),
					Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.PingRequest"),
				})
			case "extra envelope field":
				input.Field = append(input.Field, &descriptorpb.FieldDescriptorProto{
					Name: proto.String("tenant"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				})
			case "wrong mask type":
				input.Field[1].TypeName = proto.String(".google.protobuf.Timestamp")
			}
			p, err := ParseDescriptors(Options{GoModule: "example.com/demo", DB: "sqlite"}, fds)
			if err != nil {
				t.Fatal(err)
			}
			var got string
			for _, req := range p.MaskedUpdateRequests() {
				got += req.ResourceField
			}
			if got != tc.want {
				t.Fatalf("masked update field = %q, want %q", got, tc.want)
			}
		})
	}
}
