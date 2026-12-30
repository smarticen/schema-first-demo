package sftypescript

import (
	"slices"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Check the linked policy used by sdk.ts against the original options. A port
// can add metadata without resetting a legacy method's access requirements.
func TestBrowserPolicyProjection(t *testing.T) {
	legacy := &v1.AuthPolicy{Roles: []string{"owner"}, Permissions: []string{"row:write"}, ScopeField: "id"}
	for _, tc := range []struct {
		name   string
		old    *v1.AuthPolicy
		auth   *v2.AuthPolicySpec
		public bool
	}{
		{"Unmarked", nil, nil, true},
		{"Public", nil, &v2.AuthPolicySpec{Public: true}, true},
		{"Login", nil, &v2.AuthPolicySpec{}, false},
		{"Legacy", legacy, nil, false},
		{"Scoped", nil, &v2.AuthPolicySpec{
			Permissions: []string{"row:write", "group:read"}, Roles: []string{"owner", "editor"}, ScopeField: "id",
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := new(descriptorpb.MethodOptions)
			if tc.old != nil {
				proto.SetExtension(opts, v1.E_Method, &v1.MethodOptions{Auth: tc.old})
			}
			proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: tc.auth, TimeoutMs: 1000}})
			method := &descriptorpb.MethodDescriptorProto{
				Name: proto.String(tc.name), InputType: proto.String(".test.Row"), OutputType: proto.String(".test.Row"), Options: opts,
			}
			file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
				Name: proto.String("access.proto"), Package: proto.String("test"), Syntax: proto.String("proto3"),
				MessageType: []*descriptorpb.DescriptorProto{{
					Name: proto.String("Row"), Field: []*descriptorpb.FieldDescriptorProto{{
						Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
					}},
				}},
				Service: []*descriptorpb.ServiceDescriptorProto{{
					Name: proto.String("Records"), Method: []*descriptorpb.MethodDescriptorProto{method},
				}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			linked := file.Services().Get(0).Methods().Get(0)
			if err := sfopts.ValidateMethodPolicy(linked); err != nil {
				t.Fatal(err)
			}
			got := methodPolicy(linked, false)
			var wantPerms, wantRoles []string
			var wantScope string
			switch {
			case tc.auth != nil:
				wantPerms, wantRoles, wantScope = tc.auth.GetPermissions(), tc.auth.GetRoles(), tc.auth.GetScopeField()
			case tc.old != nil:
				wantPerms, wantRoles, wantScope = tc.old.GetPermissions(), tc.old.GetRoles(), tc.old.GetScopeField()
			}
			if got.Public != tc.public || got.TimeoutMS != 1000 || got.ScopeField != wantScope ||
				!slices.Equal(got.Permissions, wantPerms) || !slices.Equal(got.Roles, wantRoles) {
				t.Fatalf("projected %+v, want public=%v perms=%v roles=%v scope=%q timeout=1000", got, tc.public, wantPerms, wantRoles, wantScope)
			}
		})
	}
}
