package domain

import (
	context "context"

	"example.com/todo/internal/aipquery"
	uuid "github.com/google/uuid"
)

type Application interface {
	BeforeCreateTodo(context.Context, *Todo) error
	AfterCreateTodo(context.Context, *Todo) error
	BeforeUpdateTodo(context.Context, *Todo) error
	Principal(context.Context) (string, []string, []string, []string, error)
}
type TodoActions interface {
	Transaction
	CreateTodo(context.Context, *Todo) (*Todo, error)
	ListTodos(context.Context, ...aipquery.ListOption) ([]*Todo, error)
	GetTodo(context.Context, uuid.UUID) (*Todo, error)
	UpdateTodo(context.Context, *Todo) (*Todo, error)
	DeleteTodo(context.Context, uuid.UUID) error
}
