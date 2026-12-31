package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/aipquery"
	app "example.com/todo/internal/biz"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/service"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeTodoRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.Todo
}

func newTestTodoService() *service.TodoService {
	repo := &fakeTodoRepo{items: map[uuid.UUID]*domain.Todo{}}
	events := domain.NewEventBus()
	todo := domain.NewTodoUsecase(repo)
	work := app.Build(domain.Dependencies{TodoRepo: repo, Todo: todo, Events: events})
	return service.NewTodoService(todo, work)
}

// A masked update must read and write the same record inside one transaction.
type readIDKey struct{}

func (r *fakeTodoRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(context.WithValue(ctx, readIDKey{}, new(uuid.UUID)))
}

func (r *fakeTodoRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Todo, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrTodoNotFound
	}
	if read, ok := ctx.Value(readIDKey{}).(*uuid.UUID); ok {
		*read = id
	}
	c := *item
	return &c, nil
}

func (r *fakeTodoRepo) ListTodos(_ context.Context, opts ...aipquery.ListOption) ([]*domain.Todo, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	out := make([]*domain.Todo, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			c := *item
			out = append(out, &c)
		}
	}
	if options.Offset >= len(out) {
		return []*domain.Todo{}, nil
	}
	end := min(options.Offset+options.Limit, len(out))
	return out[options.Offset:end], nil
}

func (r *fakeTodoRepo) CreateTodo(_ context.Context, in *domain.Todo) (*domain.Todo, error) {
	now := time.Now()
	c := *in
	c.ID = uuid.Must(uuid.NewV7())
	c.Status = domain.TodoStatusActive
	c.CreatedAt = now
	c.UpdatedAt = now
	r.order = append(r.order, c.ID)
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeTodoRepo) UpdateTodo(ctx context.Context, in *domain.Todo) (*domain.Todo, error) {
	if read, ok := ctx.Value(readIDKey{}).(*uuid.UUID); !ok || *read != in.ID {
		return nil, errors.New("masked update lost its read transaction")
	}
	cur, ok := r.items[in.ID]
	if !ok {
		return nil, domain.ErrTodoNotFound
	}
	c := *in
	c.Status = cur.Status
	c.CreatedAt = cur.CreatedAt
	c.UpdatedAt = time.Now()
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeTodoRepo) DeleteTodo(_ context.Context, id uuid.UUID) error {
	if _, ok := r.items[id]; !ok {
		return domain.ErrTodoNotFound
	}
	delete(r.items, id)
	return nil
}

func TestTodoServiceCRUD(t *testing.T) {
	ctx := t.Context()
	svc := newTestTodoService()
	created, err := svc.CreateTodo(ctx, &todov1.CreateTodoRequest{Todo: &todov1.Todo{Title: "  Buy milk  "}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if created.GetTitle() != "Buy milk" {
		t.Fatalf("unexpected title %q", created.GetTitle())
	}
	if _, err := svc.GetTodo(ctx, &todov1.GetTodoRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	updated, err := svc.UpdateTodo(ctx, &todov1.UpdateTodoRequest{
		Todo:       &todov1.Todo{Id: created.GetId(), Title: "  Buy tea  ", Completed: true},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	})
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if updated.GetTitle() != "Buy tea" || updated.GetCompleted() {
		t.Fatalf("expected a trimmed title and unchanged completion state, got %v", updated)
	}
	page, err := svc.ListTodos(ctx, &todov1.ListTodosRequest{})
	if err != nil || len(page.GetTodos()) != 1 || page.GetTodos()[0].GetTitle() != "Buy tea" {
		t.Fatalf("list after update = %v, %v", page, err)
	}
	if _, err := svc.DeleteTodo(ctx, &todov1.DeleteTodoRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetTodo(ctx, &todov1.GetTodoRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
