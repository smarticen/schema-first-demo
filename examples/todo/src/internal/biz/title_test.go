package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	gen "example.com/todo/internal/biz"
	"github.com/google/uuid"
)

func TestTodoTitleIsTrimmed(t *testing.T) {
	app := Build(gen.Dependencies{Events: gen.NewEventBus()})
	item := &gen.Todo{ID: uuid.New(), Title: "  ship it  "}
	if err := app.BeforeCreateTodo(t.Context(), item); err != nil {
		t.Fatalf("BeforeCreateTodo error = %v", err)
	}
	if item.Title != "ship it" {
		t.Fatalf("created title = %q, want %q", item.Title, "ship it")
	}
	item.Title = "  ship more  "
	if err := app.BeforeUpdateTodo(t.Context(), item); err != nil {
		t.Fatalf("BeforeUpdateTodo error = %v", err)
	}
	if item.Title != "ship more" {
		t.Fatalf("updated title = %q, want %q", item.Title, "ship more")
	}
}

func TestAuditOnlyRecordsCommittedCreates(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	bus := gen.NewEventBus()
	bus.Subscribe("todo.v1.TodoCreatedEvent", func(_ context.Context, raw any) error {
		event, ok := raw.(*todov1.TodoCreatedEvent)
		if !ok || event.GetId() == "" || !event.GetCreatedAt().IsValid() || event.GetTitle() != "" {
			t.Error("audit event must contain only id and creation time")
		}
		return nil
	})
	app := Build(gen.Dependencies{Events: bus})
	rt := gen.NewApplicationRuntimes(app)[0]
	done := make(chan error, 1)
	go func() { done <- rt.Start(context.Background()) }()

	const count = 64
	ids := make([]uuid.UUID, count)
	var writers sync.WaitGroup
	for i := range ids {
		writers.Go(func() {
			saved := &gen.Todo{ID: uuid.New(), Title: "private title", Content: "private content", CreatedAt: time.Now()}
			ids[i] = saved.ID
			if err := app.AfterCreateTodo(t.Context(), saved); err != nil {
				t.Error(err)
				return
			}
			// The queued event must remain independent of subsequent edits.
			saved.ID = uuid.Nil
		})
	}
	writers.Wait()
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
	if err := app.AfterCreateTodo(t.Context(), &gen.Todo{ID: uuid.New(), Title: "after shutdown", CreatedAt: time.Now()}); err != nil {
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
