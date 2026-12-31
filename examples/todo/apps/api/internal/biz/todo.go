package biz

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/workers"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type application struct {
	events *domain.EventBus
	token  string
	local  bool
}

// Build connects the handwritten actions to the use case and event bus.
func Build(d domain.Dependencies) domain.Application {
	return &application{
		events: d.Events,
		token:  os.Getenv("TODO_TOKEN"), local: os.Getenv("TODO_DEV_LOCAL") == "1",
	}
}

func (app *application) BeforeCreateTodo(_ context.Context, item *domain.Todo) error {
	if item != nil {
		item.Title = strings.TrimSpace(item.Title)
	}
	return nil
}

func (app *application) AfterCreateTodo(ctx context.Context, saved *domain.Todo) error {
	if app.events != nil && saved != nil {
		app.notifyCreated(ctx, saved)
	}
	return nil
}

func (app *application) BeforeUpdateTodo(_ context.Context, item *domain.Todo) error {
	if item != nil {
		item.Title = strings.TrimSpace(item.Title)
	}
	return nil
}

func (app *application) notifyCreated(ctx context.Context, saved *domain.Todo) {
	// Snapshot just the audit fields. The caller retains its mutable Todo.
	event := &todov1.TodoCreatedEvent{Id: saved.ID.String(), CreatedAt: timestamppb.New(saved.CreatedAt)}
	// The insert already committed. Bound the wait and never retry the write.
	delivery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Millisecond)
	defer cancel()
	if err := app.events.Publish(delivery, domain.AuditEventName, event); err != nil {
		slog.WarnContext(ctx, "todo.audit_dropped", "todo_id", event.Id)
	}
}

func (app *application) RegisterWorkers(rt *workers.Runtime) {
	domain.SubscribeTodoCreated(rt, app.events, uint64(0), recordCreated)
}

func nextOrdinal(count uint64) uint64 {
	return count + 1
}

func recordCreated(ctx context.Context, count uint64, event *todov1.TodoCreatedEvent) uint64 {
	count = nextOrdinal(count)
	slog.InfoContext(ctx, "todo.created", "ordinal", count, "todo_id", event.Id, "created_at", event.CreatedAt.AsTime())
	return count
}
