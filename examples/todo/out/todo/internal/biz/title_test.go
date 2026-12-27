package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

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

type auditRepo struct {
	TodoRepo
	err error
}

func (r auditRepo) CreateTodo(_ context.Context, in *Todo) (*Todo, error) {
	if r.err != nil {
		return nil, r.err
	}
	in.ID = uuid.New()
	in.CreatedAt = time.Now()
	return in, nil
}

func TestAuditOnlyRecordsCommittedCreates(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	bus := NewEventBus()
	audit := NewAuditUsecase(bus)
	rt := NewArchRuntime(audit)
	done := make(chan error, 1)
	go func() { done <- rt.Start(context.Background()) }()

	const count = 64
	ids := make([]uuid.UUID, count)
	uc := NewTodoUsecase(auditRepo{}, bus, audit)
	var writers sync.WaitGroup
	for i := range ids {
		writers.Go(func() {
			saved, err := uc.CreateTodo(t.Context(), &Todo{Title: "private title", Content: "private content"})
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = saved.ID
			// The queued event must remain independent of subsequent edits.
			saved.ID = uuid.Nil
		})
	}
	writers.Wait()
	failed := NewTodoUsecase(auditRepo{err: ErrTodoInvalidArgument}, bus, audit)
	if _, err := failed.CreateTodo(t.Context(), &Todo{}); !errors.Is(err, ErrTodoInvalidArgument) {
		t.Error(err)
	}
	deadline, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := rt.Stop(deadline); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline.Done():
		t.Fatal("audit supervisor did not stop")
	}
	if strings.Contains(log.String(), "private") {
		t.Fatal("audit disclosed todo data")
	}
	checkAudit(t, ids, &log)
	if _, err := uc.CreateTodo(t.Context(), &Todo{Title: "after shutdown"}); err != nil {
		t.Fatal("a failed audit delivery must not report the committed write as failed", err)
	}
	if !strings.Contains(log.String(), "todo.audit_dropped") {
		t.Fatal("missing failed-delivery warning")
	}
}

func checkAudit(t *testing.T, ids []uuid.UUID, log *bytes.Buffer) {
	t.Helper()
	pending := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		pending[id] = true
	}
	decoder := json.NewDecoder(log)
	for ordinal := 1; ordinal <= len(ids); ordinal++ {
		var record struct {
			Message string    `json:"msg"`
			Ordinal int       `json:"ordinal"`
			ID      uuid.UUID `json:"todo_id"`
		}
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if record.Message != "todo.created" || record.Ordinal != ordinal || !pending[record.ID] {
			t.Fatalf("unexpected event %+v", record)
		}
		delete(pending, record.ID)
	}
	if len(pending) != 0 || decoder.More() {
		t.Fatal("missing or duplicate audit records")
	}
}
