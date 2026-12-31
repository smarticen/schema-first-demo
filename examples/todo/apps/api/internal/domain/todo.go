package domain

import (
	"context"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/aipquery"
	"github.com/google/uuid"
)

var (
	ErrTodoNotFound        = todov1.DefaultErrorTodoNotFound()
	ErrTodoInvalidArgument = todov1.DefaultErrorTodoInvalidArgument()
)

type TodoStatus int32

const (
	TodoStatusUnspecified TodoStatus = 0
	TodoStatusActive      TodoStatus = 1
	TodoStatusDeleted     TodoStatus = 2
)

// Todo is the Todo domain object (DO).
type Todo struct {
	ID        uuid.UUID
	Title     string
	Content   string
	Completed bool
	Status    TodoStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TodoRepo is the persistence interface for Todo.
type TodoRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*Todo, error)
	ListTodos(context.Context, ...aipquery.ListOption) ([]*Todo, error)
	CreateTodo(context.Context, *Todo) (*Todo, error)
	UpdateTodo(context.Context, *Todo) (*Todo, error)
	DeleteTodo(context.Context, uuid.UUID) error
}

// TodoUsecase coordinates Todo business logic.
type TodoUsecase struct {
	repo TodoRepo
}

func NewTodoUsecase(repo TodoRepo) *TodoUsecase {
	return &TodoUsecase{repo: repo}
}

func (uc *TodoUsecase) GetTodo(ctx context.Context, id uuid.UUID) (*Todo, error) {
	if id == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *TodoUsecase) ListTodos(ctx context.Context, opts ...aipquery.ListOption) ([]*Todo, error) {
	return uc.repo.ListTodos(ctx, opts...)
}

func (uc *TodoUsecase) CreateTodo(ctx context.Context, item *Todo) (*Todo, error) {
	if item == nil {
		return nil, ErrTodoInvalidArgument
	}
	return uc.repo.CreateTodo(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *TodoUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *TodoUsecase) UpdateTodo(ctx context.Context, item *Todo) (*Todo, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	return uc.repo.UpdateTodo(ctx, item)
}

func (uc *TodoUsecase) DeleteTodo(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrTodoInvalidArgument
	}
	return uc.repo.DeleteTodo(ctx, id)
}
