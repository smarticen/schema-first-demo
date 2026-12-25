package sferrors

import (
	"strings"
	"testing"

	kerrors "schema-first-demo/internal/sfopts/kratoserrors"
	sfv1 "schema-first-demo/internal/sfopts/sfv1"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateErrorMetadataHelpers(t *testing.T) {
	officialOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(officialOpts, kerrors.E_Code, int32(409))
	proto.SetExtension(officialOpts, sfv1.E_Error, &sfv1.ErrorOptions{
		Message:   "already exists",
		Retryable: true,
		I18NKey:   "err.todo.exists",
	})
	legacyOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(legacyOpts, sfv1.E_Error, &sfv1.ErrorOptions{
		HttpStatus: 429,
		Message:    "quota exceeded",
		Retryable:  true,
		I18NKey:    "err.todo.quota",
	})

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
					{Name: proto.String("TODO_CONFLICT"), Number: proto.Int32(1), Options: officialOpts},
					{Name: proto.String("TODO_QUOTA_EXCEEDED"), Number: proto.Int32(2), Options: legacyOpts},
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
	if len(resp.File) != 1 || !strings.HasSuffix(resp.File[0].GetName(), "_error_helpers.pb.go") {
		t.Fatalf("expected one _error_helpers.pb.go file, got %d files", len(resp.File))
	}
	got := resp.File[0].GetContent()
	for _, want := range []string{
		"package v1",
		"func DefaultErrorTodoConflict() *errors.Error",
		`return ErrorTodoConflict("%s", "already exists").WithMetadata(map[string]string{"i18n_key": "err.todo.exists", "retryable": "true"})`,
		"func ErrorTodoQuotaExceeded(",
		"errors.New(429, ErrorReason_TODO_QUOTA_EXCEEDED.String()",
		"func IsTodoQuotaExceeded(err error) bool",
		`"i18n_key": "err.todo.quota"`,
		"func DefaultErrorTodoQuotaExceeded()",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated code:\n%s", want, got)
		}
	}
	for _, forbidden := range []string{
		"func ErrorTodoConflict(",
		"func IsTodoConflict(",
		"ErrorTodoUnspecified",
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf("must not duplicate official constructor %q:\n%s", forbidden, got)
		}
	}
}
