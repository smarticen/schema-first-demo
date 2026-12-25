package server

import (
	"context"
	"strings"
	"testing"

	v1 "example.com/todo/api/todo/v1"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

const testTodoID = "0190a2f6-6e3e-7c3b-9a1c-1e2f3a4b5c6d"

func TestProtoValidatorTodoRules(t *testing.T) {
	validator, err := NewProtoValidator()
	if err != nil {
		t.Fatalf("NewProtoValidator() error = %v", err)
	}

	cases := []struct {
		name    string
		req     proto.Message
		wantErr bool
	}{
		{"create rejects blank title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "  "}}, true},
		{"create accepts title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "ship it"}}, false},
		{"create rejects overlong title", &v1.CreateTodoRequest{Todo: &v1.Todo{Title: strings.Repeat("a", 201)}}, true},
		{"get rejects malformed id", &v1.GetTodoRequest{Id: "not-a-uuid"}, true},
		{"get accepts uuid", &v1.GetTodoRequest{Id: testTodoID}, false},
		{"delete rejects malformed id", &v1.DeleteTodoRequest{Id: "not-a-uuid"}, true},
		{"list accepts page size 100", &v1.ListTodosRequest{PageSize: 100}, false},
		{"list rejects page size 101", &v1.ListTodosRequest{PageSize: 101}, true},
		{"update requires mask paths", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Title: "x"}, UpdateMask: &fieldmaskpb.FieldMask{}}, true},
		{"update accepts partial mask", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Completed: true}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"completed"}}}, false},
		{"update rejects blank title in mask", &v1.UpdateTodoRequest{Todo: &v1.Todo{Id: testTodoID, Title: "  "}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validator.Validate(tc.req)
			if tc.wantErr && err == nil {
				t.Fatal("expected a validation error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestValidatorMiddlewareRejectsInvalidRequest(t *testing.T) {
	protoValidator, err := NewProtoValidator()
	if err != nil {
		t.Fatalf("NewProtoValidator() error = %v", err)
	}
	handler := validate.Validator(validateRequest(protoValidator))(func(context.Context, any) (any, error) {
		return "ok", nil
	})

	if _, err := handler(context.Background(), &v1.GetTodoRequest{Id: "not-a-uuid"}); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("expected BadRequest from validate middleware, got %v", err)
	}
	reply, err := handler(context.Background(), &v1.GetTodoRequest{Id: testTodoID})
	if err != nil || reply != "ok" {
		t.Fatalf("valid request should reach handler, got reply=%v err=%v", reply, err)
	}
}
