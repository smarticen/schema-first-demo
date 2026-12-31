package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/workers"
	"github.com/google/uuid"
)

func TestTodoTitleIsTrimmed(t *testing.T) {
	app := Build(domain.Dependencies{Events: domain.NewEventBus()})
	item := &domain.Todo{ID: uuid.New(), Title: "  ship it  "}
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
	// Exercise all 64 publishers without charging OS scheduling delays to
	// the 25 ms delivery deadline. The snapshot test uses the real clock.
	synctest.Test(t, auditOnlyRecordsCommittedCreates)
}

func auditOnlyRecordsCommittedCreates(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	bus := domain.NewEventBus()
	bus.Subscribe("todo.v1.TodoCreatedEvent", func(_ context.Context, raw any) error {
		event, ok := raw.(*todov1.TodoCreatedEvent)
		if !ok || event.GetId() == "" || !event.GetCreatedAt().IsValid() || event.GetTitle() != "" {
			t.Error("audit event must contain only id and creation time")
		}
		return nil
	})
	app := Build(domain.Dependencies{Events: bus})
	rt := domain.NewApplicationRuntimes(app)[0]
	// Match the server's synchronous startup before admitting writes.
	if err := rt.PrepareWorkers(t.Context()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rt.Start(context.Background()) }()

	const count = 64
	ids := make([]uuid.UUID, count)
	var writers sync.WaitGroup
	for i := range ids {
		writers.Go(func() {
			saved := &domain.Todo{ID: uuid.New(), Title: "private title", Content: "private content", CreatedAt: time.Now()}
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
	if err := app.AfterCreateTodo(t.Context(), &domain.Todo{ID: uuid.New(), Title: "after shutdown", CreatedAt: time.Now()}); err != nil {
		t.Fatal("a failed audit delivery must not report the committed write as failed", err)
	}
	if !strings.Contains(log.String(), "todo.audit_dropped") {
		t.Fatal("missing failed-delivery warning")
	}
}

func TestAuditSubscriptionSnapshotsBeforeAdmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	rt, events := workers.NewRuntime(), domain.NewEventBus()
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var got []string
	domain.SubscribeTodoCreated(rt, events, 0, func(_ context.Context, n int, event *todov1.TodoCreatedEvent) int {
		<-release
		if n != len(got) {
			t.Errorf("invalid ordinal %d", n)
		}
		got = append(got, event.Id)
		return n + 1
	})
	if err := rt.PrepareWorkers(ctx); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []any{nil, "wrong", (*todov1.TodoCreatedEvent)(nil)} {
		if err := events.Publish(ctx, domain.AuditEventName, invalid); err == nil {
			t.Fatalf("accepted %T", invalid)
		}
	}
	event := &todov1.TodoCreatedEvent{}
	for _, id := range []string{"one", "two"} {
		event.Id = id
		if err := events.Publish(ctx, domain.AuditEventName, event); err != nil {
			t.Fatal(err)
		}
	}
	// Delay the handler's reads until the publisher has mutated its original.
	event.Id = "changed"
	unblock()
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "one,two" {
		t.Fatalf("delivered %v", got)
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
