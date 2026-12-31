package v1

import (
	errors "github.com/go-kratos/kratos/v3/errors"
)

// DefaultErrorTodoNotFound returns TODO_NOT_FOUND with its declared default message.
func DefaultErrorTodoNotFound() *errors.Error {
	return ErrorTodoNotFound("%s", "todo not found").WithMetadata(map[string]string{"i18n_key": "err.todo.not_found"})
}

// DefaultErrorTodoInvalidArgument returns TODO_INVALID_ARGUMENT with its declared default message.
func DefaultErrorTodoInvalidArgument() *errors.Error {
	return ErrorTodoInvalidArgument("%s", "invalid todo argument").WithMetadata(map[string]string{"i18n_key": "err.todo.invalid_argument"})
}
