package sfopts

import (
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

func checkProducer(t *testing.T, f *descriptorpb.FileDescriptorProto, want string) {
	t.Helper()
	decl, err := protodesc.NewFile(f, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	err = ValidateSchemas([]protoreflect.FileDescriptor{decl})
	if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestConsumedFieldRetention(t *testing.T) {
	for _, tc := range []struct {
		name      string
		retention *descriptorpb.FieldOptions_OptionRetention
		want      string
	}{
		{"implicit", nil, ""},
		{"runtime", descriptorpb.FieldOptions_RETENTION_RUNTIME.Enum(), ""},
		{"source", descriptorpb.FieldOptions_RETENTION_SOURCE.Enum(), "RETENTION_SOURCE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A stripped policy leaves no application option to inspect.
			// The producer's declaration alone must expose this incompatibility.
			schema := v2.File_sf_arch_v2_arch_proto
			port := schema.Extensions().ByName("port")
			auth := schema.Messages().ByName("PolicySpec").Fields().ByName("auth")
			for _, field := range []protoreflect.FieldDescriptor{port, auth} {
				f := protodesc.ToFileDescriptorProto(schema)
				var decl *descriptorpb.FieldDescriptorProto
				if field.IsExtension() {
					decl = f.Extension[field.Index()]
				} else {
					decl = f.MessageType[field.Parent().Index()].Field[field.Index()]
				}
				decl.Options = &descriptorpb.FieldOptions{Retention: tc.retention}
				checkProducer(t, f, tc.want)
			}
		})
	}
}

func TestKratosExtensionDefault(t *testing.T) {
	// Proto2 allows an explicit scalar extension default. An explicit zero
	// has the same meaning as the existing implicit default.
	f := protodesc.ToFileDescriptorProto(kerrors.File_errors_errors_proto)
	f.Syntax = proto.String("proto2")
	f.MessageType = nil
	f.Extension = f.Extension[:1]
	f.Extension[0].DefaultValue = proto.String("0")
	checkProducer(t, f, "")
	f.Extension[0].DefaultValue = proto.String("503")
	checkProducer(t, f, "incompatible default")
}

func checkLinkedSchema(t *testing.T, want string, files ...*descriptorpb.FileDescriptorProto) {
	t.Helper()
	files = append(files, protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto))
	reg, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: files})
	if err != nil {
		t.Fatal(err)
	}
	var linked []protoreflect.FileDescriptor
	reg.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		linked = append(linked, fd)
		return true
	})
	err = ValidateSchemas(linked)
	if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v", want, err)
	}
}

func TestOfficialGoogleBindings(t *testing.T) {
	http := protodesc.ToFileDescriptorProto(annotations.File_google_api_http_proto)
	ext := protodesc.ToFileDescriptorProto(annotations.File_google_api_annotations_proto)
	behavior := protodesc.ToFileDescriptorProto(annotations.File_google_api_field_behavior_proto)
	checkLinkedSchema(t, "", http, ext, behavior)
	// Retain the extension name and number but swap two HTTP verbs.
	rule := annotations.E_Http.TypeDescriptor().Message()
	fields := http.MessageType[rule.Index()].Field
	get, put := fields[rule.Fields().ByName("get").Index()], fields[rule.Fields().ByName("put").Index()]
	get.Number, put.Number = put.Number, get.Number
	checkLinkedSchema(t, "google.api.HttpRule.", http, ext)
	ext.Extension[0].Number = proto.Int32(72295729)
	checkLinkedSchema(t, "incompatible extension google.api.http", http, ext)
	values := behavior.EnumType[annotations.FieldBehavior_REQUIRED.Descriptor().Index()].Value
	values[annotations.FieldBehavior_REQUIRED.Descriptor().Values().ByName("REQUIRED").Index()].Number = proto.Int32(77)
	checkProducer(t, behavior, "REQUIRED")
}

func TestExtensionVisibility(t *testing.T) {
	schema := protodesc.ToFileDescriptorProto(v2.File_sf_arch_v2_arch_proto)
	opts := new(descriptorpb.ServiceOptions)
	proto.SetExtension(opts, v2.E_Cell, &v2.CellOptions{Internal: true})
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("app.proto"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Store"), Options: opts}},
	}
	checkProducer(t, app, "") // Hand-built descriptors can omit the import graph.
	checkLinkedSchema(t, "sf.arch.v2.cell", app)
	checkLinkedSchema(t, "sf.arch.v2.cell", app, schema)
	app.Dependency = []string{schema.GetName()}
	checkLinkedSchema(t, "", app, schema)
	wrapper := &descriptorpb.FileDescriptorProto{
		Name: proto.String("wrapper.proto"), Syntax: proto.String("proto3"), Dependency: app.Dependency,
	}
	app.Dependency = []string{wrapper.GetName()}
	checkLinkedSchema(t, "sf.arch.v2.cell", app, schema, wrapper)
	wrapper.PublicDependency = []int32{0}
	checkLinkedSchema(t, "", app, schema, wrapper)
	app.Syntax, app.Edition = proto.String("editions"), descriptorpb.Edition_EDITION_2024.Enum()
	app.Dependency, app.OptionDependency = nil, []string{schema.GetName()}
	checkLinkedSchema(t, "", app, schema)
	checkLinkedSchema(t, "sf.arch.v2.cell", app)
}

func TestProtovalidateEnvelopes(t *testing.T) {
	// A new rule in FieldRules is the runtime validator's responsibility.
	// Its extension identity and payload type must still be stable.
	decl := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("field"), Extendee: proto.String(".google.protobuf.FieldOptions"), Number: proto.Int32(1159),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".buf.validate.FieldRules"),
	}
	plugin := &descriptorpb.FileDescriptorProto{
		Name: proto.String("rules.proto"), Package: proto.String("buf.validate"), Syntax: proto.String("proto2"),
		Dependency: []string{"google/protobuf/descriptor.proto"}, Extension: []*descriptorpb.FieldDescriptorProto{decl},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("FieldRules"), Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("future"), Number: proto.Int32(456), Type: descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		}}}, {Name: proto.String("OtherRules")}},
	}
	options := new(descriptorpb.FieldOptions)
	data := protowire.AppendVarint(protowire.AppendTag(nil, 456, protowire.VarintType), 1)
	options.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 1159, protowire.BytesType), data))
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("app.proto"), Syntax: proto.String("proto3"), Dependency: []string{plugin.GetName()},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Data"), Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("text"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Options: options,
		}}}},
	}
	checkLinkedSchema(t, "", app, plugin)
	app.Dependency = nil
	checkLinkedSchema(t, "buf.validate.field", app, plugin)
	decl.TypeName = proto.String(".buf.validate.OtherRules")
	checkProducer(t, plugin, "buf.validate.FieldRules")
	decl.TypeName = proto.String(".buf.validate.FieldRules")
	decl.Number = proto.Int32(98765)
	checkProducer(t, plugin, "incompatible extension buf.validate.field")
}

func TestOptionNamespaces(t *testing.T) {
	decl := &descriptorpb.FileDescriptorProto{
		Name: proto.String("policy.proto"), Syntax: proto.String("proto2"),
		Dependency:  []string{"google/protobuf/descriptor.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Policy")}},
	}
	for _, pkg := range []string{"sf.v9", "sf.arch.v42", "sf.arch.v3beta1"} {
		decl.Package = proto.String(pkg)
		checkLinkedSchema(t, "", decl) // Ordinary messages do not declare options.
		decl.MessageType[0].Extension = []*descriptorpb.FieldDescriptorProto{customOption("method", "MethodOptions", 81234)}
		checkLinkedSchema(t, "unsupported option "+pkg+".Policy.method", decl)
		decl.MessageType[0].Extension = nil
	}
}

func customOption(name, owner string, number int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Extendee: proto.String(".google.protobuf." + owner), Number: proto.Int32(number),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(),
	}
}

func TestOpaqueOptionVisibility(t *testing.T) {
	const tag = 81234
	decl := &descriptorpb.FileDescriptorProto{
		Name: proto.String("annotations.proto"), Package: proto.String("vendor.sf.v9"), Syntax: proto.String("proto2"),
		Dependency: []string{"google/protobuf/descriptor.proto"},
		Extension:  []*descriptorpb.FieldDescriptorProto{customOption("service", "ServiceOptions", tag)},
	}
	service, field := new(descriptorpb.ServiceOptions), new(descriptorpb.FieldOptions)
	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("app.proto"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Catalog"), Options: service}},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Item"), Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: field,
		}}}},
	}
	raw := protowire.AppendBytes(protowire.AppendTag(nil, tag, protowire.BytesType), []byte("private"))
	service.ProtoReflect().SetUnknown(raw)
	checkProducer(t, app, "undeclared extension 81234 of google.protobuf.ServiceOptions")
	checkLinkedSchema(t, "undeclared extension 81234 of google.protobuf.ServiceOptions", app, decl)
	app.Dependency = []string{decl.GetName()}
	checkLinkedSchema(t, "", app, decl)
	field.ProtoReflect().SetUnknown(raw)
	checkLinkedSchema(t, "undeclared extension 81234 of google.protobuf.FieldOptions", app, decl)
	decl.MessageType = []*descriptorpb.DescriptorProto{{
		Name: proto.String("Rules"), Extension: []*descriptorpb.FieldDescriptorProto{customOption("field", "FieldOptions", tag)},
	}}
	checkLinkedSchema(t, "", app, decl)
	app.Syntax, app.Edition = proto.String("editions"), descriptorpb.Edition_EDITION_2024.Enum()
	app.Dependency, app.OptionDependency = nil, []string{decl.GetName()}
	checkLinkedSchema(t, "", app, decl)
	// Future built-in fields outside extension ranges are not custom options.
	field.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 987, protowire.VarintType), 1))
	checkLinkedSchema(t, "", app, decl)
}

func TestRejectIncompatiblePortSchema(t *testing.T) {
	schema := v2.File_sf_arch_v2_arch_proto
	f := protodesc.ToFileDescriptorProto(schema)
	port := f.Extension[schema.Extensions().ByName("port").Index()]
	port.Number = proto.Int32(59999)
	checkProducer(t, f, "incompatible extension sf.arch.v2.port")

	f = protodesc.ToFileDescriptorProto(schema)
	timeout := schema.Messages().ByName("PolicySpec").Fields().ByName("timeout_ms")
	f.MessageType[timeout.Parent().Index()].Field[timeout.Index()].Type = descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	checkProducer(t, f, "incompatible field sf.arch.v2.PolicySpec.timeout_ms")

	app := &descriptorpb.FileDescriptorProto{
		Name: proto.String("app.proto"), Syntax: proto.String("proto3"),
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Catalog"), Options: new(descriptorpb.ServiceOptions)}},
	}
	app.Service[0].Options.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, v2.E_Cell.TypeDescriptor().Number(), protowire.BytesType), nil))
	checkProducer(t, app, "unsupported field")
}
