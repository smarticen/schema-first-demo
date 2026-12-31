package service

import (
	"context"
	"maps"
	"testing"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/aipquery"
	"example.com/todo/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeTodoRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.Todo
}

func newTestTodoService() *TodoService {
	return NewTodoService(domain.NewTodoUsecase(&fakeTodoRepo{items: map[uuid.UUID]*domain.Todo{}}), nil)
}

func (r *fakeTodoRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	order, items := r.order, maps.Clone(r.items)
	if err := fn(ctx); err != nil {
		r.order, r.items = order, items
		return err
	}
	return nil
}

func (r *fakeTodoRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Todo, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrTodoNotFound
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

func (r *fakeTodoRepo) UpdateTodo(_ context.Context, in *domain.Todo) (*domain.Todo, error) {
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
	ctx := context.Background()
	svc := newTestTodoService()
	created, err := svc.CreateTodo(ctx, &todov1.CreateTodoRequest{Todo: &todov1.Todo{}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if _, err := svc.GetTodo(ctx, &todov1.GetTodoRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if _, err := svc.UpdateTodo(ctx, &todov1.UpdateTodoRequest{
		Todo:       &todov1.Todo{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if _, err := svc.DeleteTodo(ctx, &todov1.DeleteTodoRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetTodo(ctx, &todov1.GetTodoRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
