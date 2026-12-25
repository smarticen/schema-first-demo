package biz

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type stubTitleRepo struct {
	created *Todo
	updated *Todo
}

func (r *stubTitleRepo) FindByID(context.Context, uuid.UUID) (*Todo, error) {
	return nil, ErrTodoNotFound
}
func (r *stubTitleRepo) ListTodos(context.Context, ...ListOption) ([]*Todo, error) {
	return nil, nil
}
func (r *stubTitleRepo) CreateTodo(_ context.Context, in *Todo) (*Todo, error) {
	r.created = in
	return in, nil
}
func (r *stubTitleRepo) UpdateTodo(_ context.Context, in *Todo) (*Todo, error) {
	r.updated = in
	return in, nil
}
func (r *stubTitleRepo) DeleteTodo(context.Context, uuid.UUID) error { return nil }

func TestTodoTitleIsTrimmed(t *testing.T) {
	repo := &stubTitleRepo{}
	usecase := NewTodoUsecase(repo, nil, nil)
	item := &Todo{ID: uuid.New(), Title: "  ship it  "}
	if _, err := usecase.CreateTodo(t.Context(), item); err != nil {
		t.Fatalf("CreateTodo error = %v", err)
	}
	if repo.created.Title != "ship it" {
		t.Fatalf("created title = %q, want %q", repo.created.Title, "ship it")
	}
	item.Title = "  ship more  "
	if _, err := usecase.UpdateTodo(t.Context(), item); err != nil {
		t.Fatalf("UpdateTodo error = %v", err)
	}
	if repo.updated.Title != "ship more" {
		t.Fatalf("updated title = %q, want %q", repo.updated.Title, "ship more")
	}
}
