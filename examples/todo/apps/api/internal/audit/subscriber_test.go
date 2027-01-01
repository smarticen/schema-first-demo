package audit

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	todo "example.com/todo/api/todo/v1"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/workers"
)

func TestCreatedSubscribers(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	rt, events := workers.NewRuntime(), domain.NewEventBus()
	var ids, copies []string
	var ordinals []uint64
	RegisterOrdered(rt, events, func(_ context.Context, n uint64, event *todo.TodoCreatedEvent) {
		ids = append(ids, event.Id)
		ordinals = append(ordinals, n)
		event.Id = "local edit"
	})
	Register(rt, events, func(_ context.Context, event *todo.TodoCreatedEvent) {
		copies = append(copies, event.Id)
	})
	if err := rt.PrepareWorkers(ctx); err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(ctx)
	want := []string{"a", "b"}
	for _, id := range want {
		event := &todo.TodoCreatedEvent{Id: id}
		if err := events.Publish(ctx, domain.AuditEventName, event); err != nil {
			t.Fatal(err)
		}
		event.Id = "publisher edit"
	}
	// Publish confirms admission. Stop drains both queues before we read results.
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, want) || !slices.Equal(copies, want) || !slices.Equal(ordinals, []uint64{1, 2}) {
		t.Fatalf("received %v and %v with ordinals %v", ids, copies, ordinals)
	}
	if err := events.Publish(ctx, domain.AuditEventName, &todo.TodoCreatedEvent{}); !errors.Is(err, workers.ErrClosed) {
		t.Fatalf("publish after stop: %v", err)
	}
}
