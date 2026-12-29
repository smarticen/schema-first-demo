package biz

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	gen "example.com/todo/internal/biz"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type application struct {
	todo   gen.TodoActions
	events *gen.EventBus
	token  string
	local  bool
}

// Build connects the handwritten actions to the generated use case and event bus.
func Build(d gen.Dependencies) gen.Application {
	return &application{
		todo: d.Todo, events: d.Events,
		token: os.Getenv("SF_TODO_TOKEN"), local: os.Getenv("SF_DEV_LOCAL") == "1",
	}
}

func shouldNotify(committed, hasBus bool) bool {
	return committed && hasBus
}

func (app *application) CreateTodo(ctx context.Context, item *gen.Todo) (*gen.Todo, error) {
	saved, err := app.todo.CreateTodo(ctx, normalize(item))
	if shouldNotify(err == nil, app.events != nil) {
		app.notifyCreated(ctx, saved)
	}
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (app *application) UpdateTodo(ctx context.Context, item *gen.Todo) (*gen.Todo, error) {
	return app.todo.UpdateTodo(ctx, normalize(item))
}

func normalize(item *gen.Todo) *gen.Todo {
	if item == nil {
		return nil
	}
	normalized := *item
	normalized.Title = strings.TrimSpace(item.Title)
	return &normalized
}

var todoCreated = string(proto.MessageName((*todov1.TodoCreatedEvent)(nil)))

func (app *application) notifyCreated(ctx context.Context, saved *gen.Todo) {
	// Snapshot just the audit fields. The caller retains its mutable Todo.
	event := &todov1.TodoCreatedEvent{Id: saved.ID.String(), CreatedAt: timestamppb.New(saved.CreatedAt)}
	// The insert already committed. Bound the wait and never retry the write.
	delivery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Millisecond)
	defer cancel()
	if err := app.events.Publish(delivery, todoCreated, event); err != nil {
		slog.WarnContext(ctx, "todo.audit_dropped", "todo_id", event.Id)
	}
}

func (app *application) RegisterArchitecture(rt *gen.ArchRuntime) {
	supervisor, actor := gen.NewAuditSupervisor(auditLog{}, 256)
	rt.Supervise(supervisor, actor)
	app.events.Subscribe(todoCreated, func(ctx context.Context, raw any) error {
		event, ok := raw.(*todov1.TodoCreatedEvent)
		if !ok || event == nil {
			return gen.ErrTodoInvalidArgument
		}
		return actor.Send(ctx, event)
	})
}

type auditLog struct{}

func (auditLog) Init() uint64 { return 0 }

func nextOrdinal(count uint64) uint64 {
	return count + 1
}

func (auditLog) Handle(ctx context.Context, count uint64, event *todov1.TodoCreatedEvent) uint64 {
	count = nextOrdinal(count)
	slog.InfoContext(ctx, "todo.created", "ordinal", count, "todo_id", event.Id, "created_at", event.CreatedAt.AsTime())
	return count
}
