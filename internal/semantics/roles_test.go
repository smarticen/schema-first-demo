package semantics

import (
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestRoleClosureAgainstSource(t *testing.T) {
	file := func(name string, roles ...*v2.RoleSpec) *descriptorpb.FileDescriptorProto {
		f := &descriptorpb.FileDescriptorProto{Name: proto.String(name), Syntax: proto.String("proto3"), Options: new(descriptorpb.FileOptions)}
		proto.SetExtension(f.Options, v2.E_FileArch, &v2.FileArchOptions{Roles: roles})
		return f
	}
	fd := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		file("dependency.proto", &v2.RoleSpec{Name: "admin", Permissions: []string{"external"}}),
		file("owned.proto",
			&v2.RoleSpec{Name: "admin", Inherits: []string{"writer", "auditor"}},
			&v2.RoleSpec{Name: "auditor", Inherits: []string{"reader"}, Permissions: []string{"audit"}},
			&v2.RoleSpec{Name: "reader", Permissions: []string{"read"}},
			&v2.RoleSpec{Name: "writer", Inherits: []string{"reader"}, Permissions: []string{"write", "read"}}),
	}}
	owned := func(s string) bool { return s == "owned.proto" }
	for name, mutate := range map[string]func(*archir.RoleSet){
		"owner":   func(s *archir.RoleSet) { s.File = "dependency.proto" },
		"direct":  func(s *archir.RoleSet) { s.Roles[0].Permissions = []string{"read"} },
		"edge":    func(s *archir.RoleSet) { s.Roles[0].Inherits = []string{"writer"} },
		"closure": func(s *archir.RoleSet) { s.Roles[0].EffectiveRoles = []string{"admin", "writer", "reader"} },
		"grant":   func(s *archir.RoleSet) { s.Roles[0].EffectivePermissions = []string{"external"} },
	} {
		t.Run(name, func(t *testing.T) {
			model, err := archir.BuildForInputs(fd, goTarget, owned)
			if err != nil {
				t.Fatal(err)
			}
			src, err := Check(fd, goTarget, owned, model)
			if err != nil {
				t.Fatal(err)
			}
			if len(src.Grants) != 4 || !slices.Equal(src.Grants[0].Permissions, []string{"audit", "read", "write"}) || !slices.Equal(src.Grants[0].Parents, []string{"writer", "auditor"}) {
				t.Fatalf("incorrect grants %+v", src.Grants)
			}
			mutate(&model.RoleSet)
			if _, err := Check(fd, goTarget, owned, model); err == nil || !strings.Contains(err.Error(), "role") {
				t.Fatalf("accepted role projection drift: %v", err)
			}
		})
	}
}
