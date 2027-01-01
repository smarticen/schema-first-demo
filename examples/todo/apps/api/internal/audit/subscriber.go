package audit

import (
	"context"

	todo "example.com/todo/api/todo/v1"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/workers"
)

// Register delivers events to one handler at a time on a dedicated queue.
func Register(rt *workers.Runtime, events *domain.EventBus, handle func(context.Context, *todo.TodoCreatedEvent)) {
	RegisterOrdered(rt, events, func(ctx context.Context, _ uint64, event *todo.TodoCreatedEvent) {
		handle(ctx, event)
	})
}

// RegisterOrdered counts completed calls within this subscription, starting at one.
func RegisterOrdered(rt *workers.Runtime, events *domain.EventBus, handle func(context.Context, uint64, *todo.TodoCreatedEvent)) {
	domain.SubscribeTodoCreated(rt, events, uint64(0), func(ctx context.Context, n uint64, event *todo.TodoCreatedEvent) uint64 {
		handle(ctx, n+1, event)
		return n + 1
	})
}
