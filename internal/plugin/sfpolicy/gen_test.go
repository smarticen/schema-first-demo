package sfpolicy

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGeneratePolicy(t *testing.T) {
	piiOpts := new(descriptorpb.FieldOptions)
	proto.SetExtension(piiOpts, v2.E_FieldContract, &v2.FieldContractOptions{Pii: true})
	createOpts := new(descriptorpb.MethodOptions)
	proto.SetExtension(createOpts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{
		Auth:       &v2.AuthPolicySpec{Permissions: []string{"user:write"}, ScopeField: "tenant_id"},
		RateLimit:  &v2.RateLimitPolicySpec{RequestsPerMinute: 60, Scope: "user"},
		Idempotent: true, AuditLog: true, TimeoutMs: 3000,
	}})
	getOpts := new(descriptorpb.MethodOptions)
	proto.SetExtension(getOpts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{
		Cache: &v2.CachePolicySpec{TtlSeconds: 30, KeyFields: []string{"id"}},
	}})

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/user/v1/user.proto"),
		Package: proto.String("user.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/demo/api/user/v1;v1"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("CreateUserRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("email"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Options: piiOpts},
					{Name: proto.String("name"), Number: proto.Int32(2), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
					{Name: proto.String("tenant_id"), Number: proto.Int32(3), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{
				Name: proto.String("GetUserRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{Name: proto.String("User")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: proto.String("UserService"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("CreateUser"), InputType: proto.String(".user.v1.CreateUserRequest"), OutputType: proto.String(".user.v1.User"), Options: createOpts},
					{Name: proto.String("UpdateUser"), InputType: proto.String(".user.v1.CreateUserRequest"), OutputType: proto.String(".user.v1.User"), Options: createOpts},
					{Name: proto.String("GetUser"), InputType: proto.String(".user.v1.GetUserRequest"), OutputType: proto.String(".user.v1.User"), Options: getOpts},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen, ""); err != nil {
		t.Fatal(err)
	}
	resp := gen.Response()
	if resp.Error != nil {
		t.Fatalf("plugin error: %s", *resp.Error)
	}
	if len(resp.File) != 1 {
		t.Fatalf("expected 1 generated file, got %d", len(resp.File))
	}
	got := resp.File[0].GetContent()
	if count := strings.Count(got, "case *CreateUserRequest:"); count != 1 {
		t.Fatalf("expected one redactor case for both audited RPCs, got %d", count)
	}
	for _, want := range []string{
		"package v1",
		"func RedactCreateUserRequest(",
		"var UserServicePolicies = map[string]UserServiceMethodPolicy{",
		`"/user.v1.UserService/CreateUser"`,
		`"/user.v1.UserService/UpdateUser"`,
		`"/user.v1.UserService/GetUser"`,
		"func NewUserServiceMiddleware(cfg UserServicePolicyConfig)",
		"func ContextWithUserServicePrincipal(",
		"func UserServicePrincipalFromContext(",
		"ScopeField:",
		`"tenant_id"`,
		"AuthorizeScope",
		"SCOPE_DENIED",
		`"scope="+scopeVal`,
		"X-Idempotency-Replay",
		"X-Cache",
		"RATE_LIMIT_EXCEEDED",
		"PERMISSION_DENIED",
		"context.WithTimeout",
		"RedactCreateUserRequest(r)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated policy file:\n%s", want, got)
		}
	}
}
