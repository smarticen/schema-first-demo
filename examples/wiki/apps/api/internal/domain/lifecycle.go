package domain

import (
	"context"
	"sync"

	"example.com/wiki/internal/workers"
)

// NewApplicationRuntimes is the Wire provider for NewRegistrar's variadic argument.
// The slice also permits projects to keep constructing registrars directly in tests.
func NewApplicationRuntimes(app Application) []*workers.Runtime {
	return []*workers.Runtime{workers.NewRuntime(app)}
}

// ChanSource can hold an element while forwarding it to the worker pool.
// Count the waiting items through the instant a worker starts. A ready slot
// always has space in data, even before the forwarding goroutine is scheduled.
type workerQueue[T any] struct {
	data    chan T
	waiting chan struct{}
	stop    chan struct{}
	mu      sync.RWMutex
	once    sync.Once
}

func newWorkerQueue[T any](capacity int) *workerQueue[T] {
	return &workerQueue[T]{data: make(chan T, capacity), waiting: make(chan struct{}, capacity), stop: make(chan struct{})}
}

func (q *workerQueue[T]) send(ctx context.Context, value T, nonblocking bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	q.mu.RLock()
	defer q.mu.RUnlock()
	select {
	case <-q.stop:
		return workers.ErrClosed
	default:
	}
	select {
	case q.waiting <- struct{}{}:
	default:
		if nonblocking {
			return workers.ErrQueueFull
		}
		select {
		case q.waiting <- struct{}{}:
		case <-q.stop:
			return workers.ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		<-q.waiting
		return err
	}
	q.data <- value
	return nil
}

func (q *workerQueue[T]) close() {
	q.once.Do(func() {
		close(q.stop)
		q.mu.Lock()
		close(q.data)
		q.mu.Unlock()
	})
}
