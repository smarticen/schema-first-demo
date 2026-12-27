package archir

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestStateFieldReferences(t *testing.T) {
	for _, tc := range []struct {
		name, scope, version, issue string
	}{
		{"field names", "tenant", "revision", ""},
		{"storage aliases", "tenant_id", "rev", ""},
		{"bad scope", "tenent", "revision", "scope_field"},
		{"bad lock", "tenant", "revivion", "version_field"},
		{"invalid increment", "tenant", "tenant", "integer"},
		{"repeated key", "labels", "revision", "scalar field"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fds := deploymentFDS()
			fd := fds.File[0]
			fd.Dependency = []string{"state.proto"}
			cell := &v2.CellOptions{State: &v2.StateSpec{
				ScopeField: tc.scope, VersionField: tc.version, StateMessage: "store.Catalog.Entry",
				Durability: &v2.DurabilitySpec{StorageRef: "db:entries"},
			}}
			proto.SetExtension(fd.Service[0].Options, v2.E_Cell, cell)
			for _, method := range []string{"CreateEntry", "UpdateEntry"} {
				fd.Service[0].Method = append(fd.Service[0].Method, &descriptorpb.MethodDescriptorProto{
					Name: proto.String(method), InputType: proto.String(".store.Catalog.Entry"), OutputType: proto.String(".store.Catalog.Entry"),
				})
			}
			tenant, revision := new(descriptorpb.FieldOptions), new(descriptorpb.FieldOptions)
			proto.SetExtension(tenant, v2.E_FieldContract, &v2.FieldContractOptions{Column: "tenant_id"})
			proto.SetExtension(revision, v1.E_Field, &v1.FieldOptions{Column: "rev"})
			state := &descriptorpb.DescriptorProto{Name: proto.String("Entry"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("tenant"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: tenant},
				{Name: proto.String("revision"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), Options: revision},
				{Name: proto.String("labels"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()},
			}}
			fds.File = append(fds.File, &descriptorpb.FileDescriptorProto{
				Name: proto.String("state.proto"), Package: proto.String("store"), Syntax: proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Catalog"), NestedType: []*descriptorpb.DescriptorProto{state}}},
			})
			_, err := Build(fds)
			if tc.issue == "" && err != nil || tc.issue != "" && (err == nil || !strings.Contains(err.Error(), tc.issue)) {
				t.Fatalf("expected %q, got %v", tc.issue, err)
			}
		})
	}
}

func TestEffectiveAccessRequirements(t *testing.T) {
	for _, test := range []string{"no policy", "authenticated", "blank permission", "blank role", "inherit v1", "allow explicit public", "conflicting grants"} {
		t.Run(test, func(t *testing.T) {
			fds := deploymentFDS()
			fd := fds.File[0]
			fd.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}}
			m := &descriptorpb.MethodDescriptorProto{
				Name: proto.String("Run"), InputType: proto.String(".demo.Msg"), OutputType: proto.String(".demo.Msg"),
				Options: new(descriptorpb.MethodOptions),
			}
			fd.Service[0].Method = []*descriptorpb.MethodDescriptorProto{m}
			switch test {
			case "blank permission":
				proto.SetExtension(m.Options, v1.E_Method, &v1.MethodOptions{Auth: &v1.AuthPolicy{Permissions: []string{"read", ""}}})
			case "authenticated", "blank role":
				auth := &v2.AuthPolicySpec{}
				if test == "blank role" {
					auth.Roles = []string{" \t "}
				}
				proto.SetExtension(m.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: auth}})
			case "inherit v1", "conflicting grants":
				proto.SetExtension(m.Options, v1.E_Method, &v1.MethodOptions{Auth: &v1.AuthPolicy{Permissions: []string{"read"}}})
				p := &v2.PolicySpec{AuditLog: true}
				if test == "conflicting grants" {
					p.Auth = &v2.AuthPolicySpec{Public: true}
				}
				proto.SetExtension(m.Options, v2.E_Port, &v2.PortOptions{Policy: p})
			case "allow explicit public":
				proto.SetExtension(m.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Public: true}}})
			}
			_, err := Build(fds)
			if strings.HasPrefix(test, "blank") {
				if err == nil || !strings.Contains(err.Error(), "blank permission or role") {
					t.Fatalf("expected malformed auth error: %v", err)
				}
				return
			} else if test == "conflicting grants" {
				if err == nil || !strings.Contains(err.Error(), "conflicting") {
					t.Fatalf("expected conflicting auth error: %v", err)
				}
				return
			} else if err != nil {
				t.Fatal(err)
			}
			file, err := protodesc.NewFile(fd, nil)
			if err != nil {
				t.Fatal(err)
			}
			policy, _ := sfopts.EffectiveMethodOptions(file.Services().Get(0).Methods().Get(0))
			auth := policy.GetAuth()
			if (auth == nil) != (test == "no policy") || auth.GetPublic() != (test == "allow explicit public") {
				t.Fatalf("wrong public or authentication default: %v", auth)
			}
			if test == "inherit v1" && (!policy.GetAuditLog() || len(auth.GetPermissions()) != 1 || auth.GetPermissions()[0] != "read") {
				t.Fatalf("lost mixed-version protection: %v", policy)
			}
		})
	}
}

func TestDuplicateMessageInFileProjection(t *testing.T) {
	var files []protoreflect.FileDescriptor
	for _, name := range []string{"a.proto", "b.proto"} {
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name: proto.String(name), Package: proto.String("demo"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Duplicated")}},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, fd)
	}
	if _, err := BuildFromFiles(files); err == nil || !strings.Contains(err.Error(), "duplicate message") {
		t.Fatalf("duplicate silently shadowed: %v", err)
	}
}

func TestExternalBoundaryCannotShadowService(t *testing.T) {
	fds := deploymentFDS()
	fds.File[0].Package = nil
	fds.File[0].Service[0].Name = proto.String("external")
	if _, err := Build(fds); err == nil || !strings.Contains(err.Error(), "external boundary") {
		t.Fatalf("ambiguous external endpoint: %v", err)
	}
}

func TestStarterStatusMatchesStorage(t *testing.T) {
	fds := deploymentFDS()
	file := fds.File[0]
	cell := &v2.CellOptions{Domain: "book", State: &v2.StateSpec{StateMessage: "demo.Book"}, Meta: map[string]string{"sf.starter": "crud"}}
	proto.SetExtension(file.Service[0].Options, v2.E_Cell, cell)
	file.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Book"), Field: []*descriptorpb.FieldDescriptorProto{{
		Name: proto.String("status"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".demo.BookStatus"),
	}}}}
	enum := &descriptorpb.EnumDescriptorProto{Name: proto.String("BookStatus")}
	file.EnumType = []*descriptorpb.EnumDescriptorProto{enum}
	for i, suffix := range []string{"UNSPECIFIED", "ACTIVE", "DELETED"} {
		enum.Value = append(enum.Value, &descriptorpb.EnumValueDescriptorProto{Name: proto.String("BOOK_STATUS_" + suffix), Number: proto.Int32(int32(i))})
	}
	for _, lang := range []v2.TargetLanguage{v2.TargetLanguage_TARGET_LANGUAGE_GO, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT} {
		for _, swapped := range []bool{false, true} {
			enum.Value[1].Number, enum.Value[2].Number = proto.Int32(1), proto.Int32(2)
			if swapped {
				enum.Value[1].Number, enum.Value[2].Number = enum.Value[2].Number, enum.Value[1].Number
			}
			_, err := BuildWithLanguage(fds, lang)
			if !swapped && err != nil || swapped && (err == nil || !strings.Contains(err.Error(), "BOOK_STATUS_ACTIVE = 1")) {
				t.Fatalf("lang %s, swapped %v: %v", lang, swapped, err)
			}
		}
	}
	delete(cell.Meta, "sf.starter")
	if _, err := Build(fds); err != nil {
		t.Fatalf("ordinary enum: %v", err)
	}
}
