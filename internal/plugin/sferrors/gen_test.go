package sferrors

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

func TestGenerateErrors(t *testing.T) {
	// Build (sf.v1.error) extension bytes for TODO_QUOTA_EXCEEDED
	var errRaw []byte
	errRaw = protowire.AppendTag(errRaw, 1, protowire.VarintType)
	errRaw = protowire.AppendVarint(errRaw, 429)
	errRaw = protowire.AppendTag(errRaw, 2, protowire.BytesType)
	errRaw = protowire.AppendString(errRaw, "quota exceeded")
	errRaw = protowire.AppendTag(errRaw, 3, protowire.VarintType)
	errRaw = protowire.AppendVarint(errRaw, 1)
	errRaw = protowire.AppendTag(errRaw, 4, protowire.BytesType)
	errRaw = protowire.AppendString(errRaw, "err.todo.quota")

	var extWrap []byte
	extWrap = protowire.AppendTag(extWrap, sfopts.ExtError, protowire.BytesType)
	extWrap = protowire.AppendBytes(extWrap, errRaw)
	quotaOpts := &descriptorpb.EnumValueOptions{}
	if err := proto.Unmarshal(extWrap, quotaOpts); err != nil {
		t.Fatal(err)
	}

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/todo/v1/error_reason.proto"),
		Package: proto.String("todo.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/demo/api/todo/v1;v1"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name: proto.String("ErrorReason"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("TODO_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("TODO_NOT_FOUND"), Number: proto.Int32(1)},
					{Name: proto.String("TODO_INVALID_ARGUMENT"), Number: proto.Int32(2)},
					{Name: proto.String("TODO_CONFLICT"), Number: proto.Int32(3)},
					{Name: proto.String("TODO_QUOTA_EXCEEDED"), Number: proto.Int32(4), Options: quotaOpts},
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
		t.Fatalf("protogen.New: %v", err)
	}
	if err := Generate(gen); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	resp := gen.Response()
	if resp.Error != nil {
		t.Fatalf("plugin response error: %s", *resp.Error)
	}
	if len(resp.File) != 1 {
		t.Fatalf("expected 1 generated file, got %d", len(resp.File))
	}
	got := resp.File[0].GetContent()
	for _, want := range []string{
		"package v1",
		"func ErrorTodoNotFound(",
		"errors.New(404, ErrorReason_TODO_NOT_FOUND.String()",
		"func IsTodoNotFound(err error) bool",
		"func ErrorTodoInvalidArgument(",
		"errors.New(400, ErrorReason_TODO_INVALID_ARGUMENT.String()",
		"func ErrorTodoConflict(",
		"errors.New(409, ErrorReason_TODO_CONFLICT.String()",
		"func ErrorTodoQuotaExceeded(",
		"errors.New(429, ErrorReason_TODO_QUOTA_EXCEEDED.String()",
		`"i18n_key": "err.todo.quota"`,
		`"retryable": "true"`,
		"func DefaultErrorTodoQuotaExceeded()",
		`ErrorTodoQuotaExceeded("quota exceeded")`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated code:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ErrorTodoUnspecified") {
		t.Errorf("UNSPECIFIED enum value must be skipped:\n%s", got)
	}
}
