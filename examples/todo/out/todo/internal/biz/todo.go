package biz

import (
	"context"
	"log/slog"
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
	if item == nil {
		return nil, ErrTodoInvalidArgument
	}
	item.Title = strings.TrimSpace(item.Title)
	saved, err := uc.repo.CreateTodo(ctx, item)
	if err != nil {
		return nil, err
	}
	if uc.events != nil {
		uc.notifyCreated(ctx, saved)
	}
	return saved, nil
}

func (uc *TodoUsecase) UpdateTodo(ctx context.Context, item *Todo) (*Todo, error) {
	if item == nil || item.ID == uuid.Nil {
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

const todoCreated = "todo.v1.TodoCreatedEvent"

// Project only the fields needed by the audit trail. Never retain a pointer to
// the caller's mutable Todo or log its title or content.
type TodoCreatedEvent struct {
	ID        uuid.UUID
	CreatedAt time.Time
}

func (uc *TodoUsecase) notifyCreated(ctx context.Context, saved *Todo) {
	event := TodoCreatedEvent{ID: saved.ID, CreatedAt: saved.CreatedAt}
	// The insert has already committed. Bound mailbox backpressure without
	// turning a failed notification into a misleading create failure.
	delivery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Millisecond)
	defer cancel()
	if err := uc.events.Publish(delivery, todoCreated, event); err != nil {
		slog.WarnContext(ctx, "todo.audit_dropped", "todo_id", event.ID)
	}
}

func (audit *AuditUsecase) RegisterArchitecture(rt *ArchRuntime) {
	supervisor, actor := NewAuditSupervisor(auditLog{}, 256)
	rt.Supervise(supervisor, actor)
	audit.events.Subscribe(todoCreated, func(ctx context.Context, raw any) error {
		event, ok := raw.(TodoCreatedEvent)
		if !ok {
			return ErrTodoInvalidArgument
		}
		return actor.Send(ctx, event)
	})
}

type auditLog struct{}

func (auditLog) Init() uint64 { return 0 }

func (auditLog) Handle(ctx context.Context, count uint64, event TodoCreatedEvent) uint64 {
	count++
	slog.InfoContext(ctx, "todo.created", "ordinal", count, "todo_id", event.ID, "created_at", event.CreatedAt)
	return count
}
