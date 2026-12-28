package codegen

import (
	"slices"
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestOutputOnlyStorageFields(t *testing.T) {
	fds := syntheticArticleFDS()
	article := fds.File[len(fds.File)-1].MessageType[0]
	behaviors := map[string][]annotations.FieldBehavior{
		"published": {annotations.FieldBehavior_OUTPUT_ONLY},
		"views":     {annotations.FieldBehavior_OUTPUT_ONLY, annotations.FieldBehavior_IMMUTABLE},
	}
	for _, field := range article.Field {
		if rules, ok := behaviors[field.GetName()]; ok {
			field.Options = new(descriptorpb.FieldOptions)
			proto.SetExtension(field.Options, annotations.E_FieldBehavior, rules)
		}
	}
	p, err := ParseDescriptors(Options{GoModule: "example.com/demo", DB: "sqlite"}, fds)
	if err != nil {
		t.Fatal(err)
	}
	svc := p.PublicServices()[0]
	names := func(fields []*FieldModel) []string {
		var out []string
		for _, field := range fields {
			out = append(out, field.ProtoName)
		}
		return out
	}
	if got := names(svc.MutableFields()); !slices.Equal(got, []string{"title"}) {
		t.Errorf("client can update %v", got)
	}
	if got := names(svc.StorageUpdateFields()); !slices.Equal(got, []string{"title", "published"}) {
		t.Errorf("application can update %v", got)
	}
	svc.HasUpdateMask = false
	if got := names(svc.StorageUpdateFields()); !slices.Equal(got, []string{"title"}) {
		t.Errorf("unmasked request can replace server-owned fields: %v", got)
	}
}

func TestMaskedResourcePreservesOtherRequiredChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"plain", ""}, {"flat", "article"}, {"reversed", "article"},
		{"nested", ""}, {"scalar map", "article"}, {"message map", ""},
		{"extra envelope field", ""}, {"wrong mask type", ""},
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
			case "scalar map", "message map":
				value := &descriptorpb.FieldDescriptorProto{Name: proto.String("value"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()}
				if tc.name == "message map" {
					value.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
					value.TypeName = proto.String(".article.v1.PingRequest")
				}
				resource.NestedType = append(resource.NestedType, &descriptorpb.DescriptorProto{
					Name: proto.String("ConfigEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
					Field: []*descriptorpb.FieldDescriptorProto{
						{Name: proto.String("key"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
						value,
					},
				})
				resource.Field = append(resource.Field, &descriptorpb.FieldDescriptorProto{
					Name: proto.String("config"), Number: proto.Int32(10), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
					Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".article.v1.Article.ConfigEntry"),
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
