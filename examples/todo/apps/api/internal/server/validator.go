package server

import (
	"sync"

	"buf.build/go/protovalidate"
	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/apphost"
	"google.golang.org/protobuf/proto"
	updatepb "google.golang.org/protobuf/types/known/fieldmaskpb"
)

// NewProtoValidator precompiles the buf.validate rules declared on every public RPC request message.
func NewProtoValidator() (protovalidate.Validator, error) {
	return compiledValidator()
}

var compiledValidator = sync.OnceValues(func() (protovalidate.Validator, error) {
	return protovalidate.New(
		protovalidate.WithMessages(
			&todov1.CreateTodoRequest{},
			&todov1.ListTodosRequest{},
			&todov1.GetTodoRequest{},
			&todov1.UpdateTodoRequest{},
			&todov1.DeleteTodoRequest{},
		),
		protovalidate.WithDisableLazy(),
		protovalidate.WithFailFast(),
	)
})

// REQUIRED on the request envelope and identity always applies. Only
// selected resource fields participate in a partial update. Protovalidate
// still evaluates the complete request, including application CEL rules.
func validateRequired(msg proto.Message) error {
	var mask *updatepb.FieldMask
	var field string
	switch request := msg.(type) {
	case *todov1.UpdateTodoRequest:
		field, mask = "todo", request.GetUpdateMask()
	}
	return apphost.RequiredFields(msg, field, mask)
}

var validatePolicyRequest = apphost.PolicyCheck(NewProtoValidator, validateRequired)
