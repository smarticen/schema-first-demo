package data

import (
	"context"
	"testing"
	"time"

	"example.com/todo/internal/aipquery"
	"example.com/todo/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

func TestTodoRepoCRUD(t *testing.T) {
	ctx := context.Background()
	data := newTestData(t)
	if data.dialect == "sqlite" {
		// Isolate single-table repository tests from parent table fixtures.
		_, _ = data.db.Exec("PRAGMA foreign_keys = OFF")
	}
	repo := NewTodoRepo(data)

	input := &domain.Todo{
		Title:     "sample-title-1",
		Content:   "sample-content-1",
		Completed: false,
	}
	created, err := repo.CreateTodo(ctx, input)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected generated UUID")
	}

	got, err := repo.FindByID(ctx, created.ID)
	if err != nil || got.ID != created.ID {
		t.Fatalf("FindByID failed: %v", err)
	}

	list, err := repo.ListTodos(ctx, aipquery.ListLimit(10))
	if err != nil || len(list) != 1 {
		t.Fatalf("List got %d items, err=%v", len(list), err)
	}

	updated, err := repo.UpdateTodo(ctx, &domain.Todo{
		ID:        created.ID,
		Title:     "sample-title-2",
		Content:   "sample-content-2",
		Completed: true,
	})
	if err != nil || updated.ID != created.ID {
		t.Fatalf("Update failed: %v", err)
	}

	if err := repo.DeleteTodo(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.FindByID(ctx, created.ID); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	_ = time.Second
}
