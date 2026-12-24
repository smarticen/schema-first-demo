package biz

import (
	"github.com/google/uuid"
	"testing"
)

func TestEmptyTodoTitle(t *testing.T) {
	usecase := &TodoUsecase{}
	item := &Todo{ID: uuid.New(), Title: "  "}
	if _, err := usecase.CreateTodo(t.Context(), item); err != ErrTodoInvalidArgument {
		t.Fatal(err)
	}
	if _, err := usecase.UpdateTodo(t.Context(), item); err != ErrTodoInvalidArgument {
		t.Fatal(err)
	}
}
