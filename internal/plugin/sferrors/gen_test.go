package sferrors

import (
	"strings"
	"testing"

	kerrors "schema-first-demo/gen/go/errors"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
	sfv1 "schema-first-demo/gen/go/sf/v1"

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
	proto.SetExtension(legacyOpts, v2.E_ErrorContract, &v2.ErrorContractOptions{FaultClass: v2.FaultClass_FAULT_CLASS_TRANSIENT})
	bare := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(bare, kerrors.E_Code, int32(403))
	faultOnly := new(descriptorpb.EnumValueOptions)
	proto.SetExtension(faultOnly, kerrors.E_Code, int32(503))
	proto.SetExtension(faultOnly, v2.E_ErrorContract, &v2.ErrorContractOptions{FaultClass: v2.FaultClass_FAULT_CLASS_FATAL_RESTART_ACTOR})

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
					{Name: proto.String("TODO_RESTART"), Number: proto.Int32(3), Options: faultOnly},
					{Name: proto.String("TODO_DENIED"), Number: proto.Int32(4), Options: bare},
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
		`"i18n_key": "err.todo.quota", "retryable": "true", "fault_class": "2"`,
		"func DefaultErrorTodoQuotaExceeded()",
		"func DefaultErrorTodoRestart()",
		"func DefaultErrorTodoDenied()",
		`return ErrorTodoDenied("%s", "")`,
		`return ErrorTodoRestart("%s", "").WithMetadata(map[string]string{"fault_class": "3"})`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated code:\n%s", want, got)
		}
	}
	for _, forbidden := range []string{
		"func ErrorTodoConflict(",
		"func IsTodoConflict(",
		"func ErrorTodoRestart(",
		"func ErrorTodoDenied(",
		"func IsTodoDenied(",
		"ErrorTodoUnspecified",
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf("must not duplicate official constructor %q:\n%s", forbidden, got)
		}
	}
}
