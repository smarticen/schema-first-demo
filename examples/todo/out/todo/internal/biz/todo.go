package biz

import (
	"context"
	"strings"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"github.com/google/uuid"
)

var (
	ErrTodoNotFound        = todov1.ErrorTodoNotFound("todo not found")
	ErrTodoInvalidArgument = todov1.ErrorTodoInvalidArgument("invalid todo argument")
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
	FindByID(context.Context, uuid.UUID) (*Todo, error)
	ListTodos(context.Context, ...ListOption) ([]*Todo, error)
	CreateTodo(context.Context, *Todo) (*Todo, error)
	UpdateTodo(context.Context, *Todo) (*Todo, error)
	DeleteTodo(context.Context, uuid.UUID) error
}

// TodoUsecase coordinates Todo business logic.
type TodoUsecase struct {
	repo   TodoRepo
	events *EventBus
	audit  *AuditUsecase
}

// NewTodoUsecase creates a TodoUsecase.
func NewTodoUsecase(repo TodoRepo, events *EventBus, audit *AuditUsecase) *TodoUsecase {
	return &TodoUsecase{
		repo:   repo,
		events: events,
		audit:  audit,
	}
}

func (uc *TodoUsecase) GetTodo(ctx context.Context, id uuid.UUID) (*Todo, error) {
	if id == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *TodoUsecase) ListTodos(ctx context.Context, opts ...ListOption) ([]*Todo, error) {
	return uc.repo.ListTodos(ctx, opts...)
}

func (uc *TodoUsecase) CreateTodo(ctx context.Context, item *Todo) (*Todo, error) {
	if item == nil || strings.TrimSpace(item.Title) == "" {
		return nil, ErrTodoInvalidArgument
	}
	item.Title = strings.TrimSpace(item.Title)
	return uc.repo.CreateTodo(ctx, item)
}

func (uc *TodoUsecase) UpdateTodo(ctx context.Context, item *Todo) (*Todo, error) {
	if item == nil || strings.TrimSpace(item.Title) == "" || item.ID == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	item.Title = strings.TrimSpace(item.Title)
	return uc.repo.UpdateTodo(ctx, item)
}

func (uc *TodoUsecase) DeleteTodo(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrTodoInvalidArgument
	}
	return uc.repo.DeleteTodo(ctx, id)
}
