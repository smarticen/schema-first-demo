package sfpolicy

import (
	"strings"
	"testing"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func wrapExt(extNum protowire.Number, body []byte) []byte {
	var b []byte
	b = protowire.AppendTag(b, extNum, protowire.BytesType)
	return protowire.AppendBytes(b, body)
}

func TestGeneratePolicy(t *testing.T) {
	// PII field option
	var piiRaw []byte
	piiRaw = protowire.AppendTag(piiRaw, 1, protowire.VarintType)
	piiRaw = protowire.AppendVarint(piiRaw, 1)
	piiOpts := &descriptorpb.FieldOptions{}
	if err := proto.Unmarshal(wrapExt(sfopts.ExtField, piiRaw), piiOpts); err != nil {
		t.Fatal(err)
	}

	// CreateUser method option: auth (with scope_field) + rate_limit + idempotent + audit_log + timeout
	var authRaw []byte
	authRaw = protowire.AppendTag(authRaw, 2, protowire.BytesType)
	authRaw = protowire.AppendString(authRaw, "user:write")
	authRaw = protowire.AppendTag(authRaw, 4, protowire.BytesType)
	authRaw = protowire.AppendString(authRaw, "tenant_id")
	var rlRaw []byte
	rlRaw = protowire.AppendTag(rlRaw, 1, protowire.VarintType)
	rlRaw = protowire.AppendVarint(rlRaw, 60)
	rlRaw = protowire.AppendTag(rlRaw, 2, protowire.BytesType)
	rlRaw = protowire.AppendString(rlRaw, "user")
	var createRaw []byte
	createRaw = protowire.AppendTag(createRaw, 1, protowire.BytesType)
	createRaw = protowire.AppendBytes(createRaw, authRaw)
	createRaw = protowire.AppendTag(createRaw, 2, protowire.BytesType)
	createRaw = protowire.AppendBytes(createRaw, rlRaw)
	createRaw = protowire.AppendTag(createRaw, 4, protowire.VarintType)
	createRaw = protowire.AppendVarint(createRaw, 1)
	createRaw = protowire.AppendTag(createRaw, 5, protowire.VarintType)
	createRaw = protowire.AppendVarint(createRaw, 1)
	createRaw = protowire.AppendTag(createRaw, 6, protowire.VarintType)
	createRaw = protowire.AppendVarint(createRaw, 3000)
	createOpts := &descriptorpb.MethodOptions{}
	if err := proto.Unmarshal(wrapExt(sfopts.ExtMethod, createRaw), createOpts); err != nil {
		t.Fatal(err)
	}

	// GetUser method option: cache
	var cacheRaw []byte
	cacheRaw = protowire.AppendTag(cacheRaw, 1, protowire.VarintType)
	cacheRaw = protowire.AppendVarint(cacheRaw, 30)
	cacheRaw = protowire.AppendTag(cacheRaw, 2, protowire.BytesType)
	cacheRaw = protowire.AppendString(cacheRaw, "id")
	var getRaw []byte
	getRaw = protowire.AppendTag(getRaw, 3, protowire.BytesType)
	getRaw = protowire.AppendBytes(getRaw, cacheRaw)
	getOpts := &descriptorpb.MethodOptions{}
	if err := proto.Unmarshal(wrapExt(sfopts.ExtMethod, getRaw), getOpts); err != nil {
		t.Fatal(err)
	}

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
	if err := Generate(gen); err != nil {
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
