package archir

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func roleFile(t *testing.T, pkg string, roles ...*v2.RoleSpec) protoreflect.FileDescriptor {
	t.Helper()
	f := &descriptorpb.FileDescriptorProto{
		Name: proto.String(pkg + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		Options: new(descriptorpb.FileOptions),
	}
	if len(roles) != 0 {
		proto.SetExtension(f.Options, v2.E_FileArch, &v2.FileArchOptions{Roles: roles})
	}
	md := &descriptorpb.MethodDescriptorProto{
		Name: proto.String("Read"), InputType: proto.String("Row"), OutputType: proto.String("Row"), Options: new(descriptorpb.MethodOptions),
	}
	proto.SetExtension(md.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Roles: []string{"reader"}}}})
	f.MessageType = []*descriptorpb.DescriptorProto{{Name: proto.String("Row")}}
	f.Service = []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("S"), Method: []*descriptorpb.MethodDescriptorProto{md}}}
	fd, err := protodesc.NewFile(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fd
}

func TestRoleProjection(t *testing.T) {
	specs := []*v2.RoleSpec{
		{Name: "writer", Permissions: []string{"write"}, Inherits: []string{"reader"}},
		{Name: "owner", Inherits: []string{"writer", "auditor"}},
		{Name: "auditor", Permissions: []string{"audit", "read"}, Inherits: []string{"reader"}},
		{Name: "reader", Permissions: []string{"read"}},
	}
	files := []protoreflect.FileDescriptor{roleFile(t, "roles", specs...), roleFile(t, "notes")}
	arch, err := BuildFromFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	owner := arch.RoleSet.Roles[1]
	if arch.RoleSet.File != "roles.proto" || owner.Name != "owner" ||
		!slices.Equal(owner.Inherits, []string{"auditor", "writer"}) ||
		!slices.Equal(owner.EffectiveRoles, []string{"auditor", "owner", "reader", "writer"}) ||
		!slices.Equal(owner.EffectivePermissions, []string{"audit", "read", "write"}) {
		t.Fatalf("incorrect diamond projection: %+v", arch.RoleSet)
	}
	slices.Reverse(specs)
	reordered, err := CollectRoles([]protoreflect.FileDescriptor{files[1], roleFile(t, "roles", specs...)})
	if err != nil || !reflect.DeepEqual(arch.RoleSet, reordered) {
		t.Fatalf("declaration order changed grants: %v, %v", reordered, err)
	}
	// An imported role definition must not turn a service using externally
	// provisioned roles into a local issuer of permissions.
	local, err := BuildFromFilesForInputs(files, 0, func(name string) bool { return name == "notes.proto" })
	if err != nil || len(local.RoleSet.Roles) != 0 {
		t.Fatalf("import-only grants leaked: %v, %v", local, err)
	}
}

func TestRejectInvalidRoleModels(t *testing.T) {
	reader := &v2.RoleSpec{Name: "reader"}
	for _, tc := range []struct {
		want  string
		specs []*v2.RoleSpec
	}{
		{"duplicate role", []*v2.RoleSpec{reader, reader}},
		{"invalid", []*v2.RoleSpec{{Name: " "}}},
		{"invalid", []*v2.RoleSpec{{Name: "a,b"}}},
		{"invalid", []*v2.RoleSpec{{Name: "a\nb"}}},
		{"duplicate permission", []*v2.RoleSpec{{Name: "reader", Permissions: []string{"read", "read"}}}},
		{"duplicate parent", []*v2.RoleSpec{reader, {Name: "writer", Inherits: []string{"reader", "reader"}}}},
		{"inherits unknown", []*v2.RoleSpec{{Name: "reader", Inherits: []string{"r"}}}},
		{"cycle", []*v2.RoleSpec{{Name: "reader", Inherits: []string{"reader"}}}},
		{"cycle", []*v2.RoleSpec{{Name: "reader", Inherits: []string{"a"}}, {Name: "a", Inherits: []string{"reader"}}}},
		{"unknown role", []*v2.RoleSpec{{Name: "writer"}}},
	} {
		if _, err := CollectRoles([]protoreflect.FileDescriptor{roleFile(t, "roles", tc.specs...)}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: expected %q, got %v", tc.specs, tc.want, err)
		}
	}
	if _, err := CollectRoles([]protoreflect.FileDescriptor{roleFile(t, "one", reader), roleFile(t, "two", reader)}); err == nil || !strings.Contains(err.Error(), "once") {
		t.Fatalf("accepted two sources of role definitions: %v", err)
	}
}
