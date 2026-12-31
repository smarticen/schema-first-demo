package sfpolicy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestRoleProjection(t *testing.T) {
	roles := []*v2.RoleSpec{
		{Name: "reader", Permissions: []string{"book:read"}},
		{Name: "editor", Inherits: []string{"reader"}, Permissions: []string{"book:edit"}},
		{Name: "reviewer", Inherits: []string{"reader"}, Permissions: []string{"book:review"}},
		{Name: "lead", Inherits: []string{"editor", "reviewer"}},
		{Name: "guest"},
	}
	// Longer than Casbin's default hierarchy limit. Every intermediate role
	// must inherit even though it has no direct policy of its own.
	parent := "lead"
	for i := range 13 {
		name := fmt.Sprintf("deep%d", i)
		roles = append(roles, &v2.RoleSpec{Name: name, Inherits: []string{parent}})
		parent = name
	}
	input := &descriptorpb.FileDescriptorProto{
		Name: proto.String("policy/v1/roles.proto"), Syntax: proto.String("proto3"), Package: proto.String("policy.v1"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.org/app/policy/v1")},
	}
	proto.SetExtension(input.Options, v2.E_FileArch, &v2.FileArchOptions{Roles: roles})
	method := &descriptorpb.MethodDescriptorProto{
		Name: proto.String("Review"), InputType: proto.String(".api.Query"), OutputType: proto.String(".api.Query"),
		Options: &descriptorpb.MethodOptions{},
	}
	proto.SetExtension(method.Options, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{
		Roles: []string{"editor"}, Permissions: []string{"book:read", "book:review"}, ScopeField: "value",
	}}})
	api := &descriptorpb.FileDescriptorProto{
		Name: proto.String("api/book.proto"), Syntax: proto.String("proto3"), Package: proto.String("api"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.org/app/api")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Query"), Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("value"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		}}}},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("Book"), Method: []*descriptorpb.MethodDescriptorProto{method}}},
	}
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{api.GetName(), input.GetName()}, ProtoFile: []*descriptorpb.FileDescriptorProto{api, input},
		Parameter: proto.String("paths=source_relative"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}
	out := gen.Response()
	if out.GetError() != "" || len(out.File) != 2 {
		t.Fatalf("expected shared RBAC and API policies: %q (%d files)", out.GetError(), len(out.File))
	}
	if testing.Short() {
		return
	}
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range out.File {
		write(f.GetName(), f.GetContent())
	}
	write("go.mod", `module example.org/app

go 1.26.11

require (
	github.com/casbin/casbin/v3 v3.12.0
	github.com/go-kratos/kratos/v3 v3.0.0
	google.golang.org/protobuf v1.36.12
)
`)
	// Compare the compiled Casbin result to the same normalized model that
	// the TypeScript plugin receives, for every role in the graph.
	set, err := archir.CollectRoles([]protoreflect.FileDescriptor{gen.FilesByPath[input.GetName()].Desc})
	if err != nil {
		t.Fatal(err)
	}
	var checks strings.Builder
	checks.WriteString(roleTest)
	for _, role := range set.Roles {
		fmt.Fprintf(&checks, "check(%q, %#v, %#v)\n", role.Name, role.EffectiveRoles, role.EffectivePermissions)
	}
	write("api/roles_test.go", checks.String()+"}\n")
	cmd := exec.Command("go", "test", "-mod=mod", "./...")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated RBAC: %v\n%s", err, output)
	}
}

const roleTest = `package api

import (
	"context"
	"errors"
	"slices"
	"testing"

	"example.org/app/policy/v1/rbac"
	"github.com/go-kratos/kratos/v3/transport"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type server struct{ transport.Transporter }
func (server) Operation() string { return "/api.Book/Review" }
func (server) RequestHeader() transport.Header { return nil }

func TestAccess(t *testing.T) {
	for _, tc := range []struct{ role, scope string; allow bool }{
		{"lead", "team", true}, {"deep12", "team", true},
		{"lead", "foreign", false}, {"guest", "team", false},
		{"editor", "team", false}, {"reviewer", "team", false},
	} {
		handler := NewBookMiddleware(BookPolicyConfig{
			Auth: func(context.Context, transport.Header) (BookPrincipal, error) {
				return BookPrincipal{ID: "user", Roles: []string{tc.role}}, nil
			},
			AuthorizeScope: func(ctx context.Context, p BookPrincipal, scope string, _, _ []string) error {
				if !slices.Contains(p.Roles, "editor") || scope != "team" { return errors.New("scope") }
				return nil
			},
		})(func(ctx context.Context, _ any) (any, error) {
			p, ok := BookPrincipalFromContext(ctx)
			if !tc.allow || !ok || !slices.Contains(p.Permissions, "book:read") { t.Fatalf("unexpected caller %+v", p) }
			return nil, nil
		})
		_, err := handler(transport.NewServerContext(context.Background(), server{}), wrapperspb.String(tc.scope))
		if (err == nil) != tc.allow { t.Fatalf("%+v: %v", tc, err) }
	}
}

func TestRoles(t *testing.T) {
	if rbac.HasPermission("missing", "book:read") || !rbac.HasPermission("deep12", "book:review") { t.Fatal("invalid grants") }
	p := rbac.Permissions("lead")
	p[0] = "write:admin"
	if rbac.HasPermission("lead", "write:admin") || rbac.Permissions("lead")[0] != "book:edit" { t.Fatal("shared grant mutated") }
	roles, perms := rbac.Expand([]string{"editor", "reviewer", "editor", "external"}, []string{"custom", "book:edit"})
	if !slices.Equal(roles, []string{"editor", "reviewer", "external", "reader"}) || !slices.Equal(perms, []string{"custom", "book:edit", "book:read", "book:review"}) {
		t.Fatal(roles, perms)
	}
	check := func(name string, wantRoles, wantPermissions []string) {
		roles, perms := rbac.Expand([]string{name}, nil)
		slices.Sort(roles)
		if !slices.Equal(roles, wantRoles) || !slices.Equal(perms, wantPermissions) { t.Fatal(name, roles, perms, wantRoles, wantPermissions) }
	}
`

func TestRoleTemplateDirectory(t *testing.T) {
	input := &descriptorpb.FileDescriptorProto{
		Name: proto.String("roles.proto"), Syntax: proto.String("proto3"), Package: proto.String("access.v1"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.org/app/access/v1")},
	}
	proto.SetExtension(input.Options, v2.E_FileArch, &v2.FileArchOptions{Roles: []*v2.RoleSpec{{Name: "reader"}}})
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "go"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go/rbac.go.tmpl"), []byte("package rbac\nconst ProjectRoles = {{len .Roles}}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, override := range []string{dir, ""} {
		gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
			FileToGenerate: []string{input.GetName()}, ProtoFile: []*descriptorpb.FileDescriptorProto{input},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := Generate(gen, override); err != nil {
			t.Fatal(err)
		}
		resp := gen.Response()
		if len(resp.File) != 1 || strings.Contains(resp.File[0].GetContent(), "const ProjectRoles = 1") != (override != "") {
			t.Fatalf("unexpected role template with directory %q: %v", override, resp)
		}
	}
}
