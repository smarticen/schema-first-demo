package domain

import (
	"context"
	"sync"
)

// Transaction executes fn inside a database transaction propagated via context.
type Transaction interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// EventHandler handles one published domain event.
type EventHandler func(ctx context.Context, event any) error

// EventBus is a lightweight in-process event bus replaceable via Google Wire.
type EventBus struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
}

// NewEventBus creates an empty in-process EventBus.
func NewEventBus() *EventBus {
	return &EventBus{handlers: map[string][]EventHandler{}}
}

// Subscribe registers a handler for the named domain event.
func (b *EventBus) Subscribe(name string, h EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[name] = append(b.handlers[name], h)
}

// Publish dispatches an event synchronously to registered handlers.
func (b *EventBus) Publish(ctx context.Context, name string, event any) error {
	b.mu.RLock()
	hs := append([]EventHandler(nil), b.handlers[name]...)
	b.mu.RUnlock()
	for _, h := range hs {
		if err := h(ctx, event); err != nil {
			return err
		}
	}
	return nil
}
