package workers

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Stage owns a processing stage. Launch must return once work can be accepted.
// Shutdown stops intake, drains accepted work and honors the shutdown deadline.
type Stage interface {
	Launch(context.Context)
	Shutdown(context.Context) error
}

// Runtime starts and stops workers. Register dependencies before their
// producers so shutdown can drain producers before closing downstream consumers.
type Runtime struct {
	actors  protoActorHost
	workers []Stage
	failure error
	start   sync.Once
	stop    sync.Once
	done    chan struct{}
	result  error
}

// NewRuntime discovers application-owned kernel registrations once, during
// construction. Workers start during preparation, Start or first explicit use.
func NewRuntime(owners ...any) *Runtime {
	rt := &Runtime{done: make(chan struct{})}
	for _, owner := range owners {
		if hooks, ok := owner.(interface{ RegisterWorkers(*Runtime) }); ok {
			hooks.RegisterWorkers(rt)
		}
	}
	return rt
}

// Add registers a bounded stage during construction, before Start or Stop.
func (rt *Runtime) Add(worker Stage) {
	rt.workers = append(rt.workers, worker)
}

// Fail reports a registration error through Start.
func (rt *Runtime) Fail(err error) {
	rt.failure = errors.Join(rt.failure, err)
}

// Start and Stop can race. Start dependencies once, in registration order,
// so producers such as rings can drain even when Stop wins that race.
func (rt *Runtime) launch(ctx context.Context) {
	rt.start.Do(func() {
		ctx = context.WithoutCancel(ctx)
		for _, worker := range rt.workers {
			if group, ok := worker.(actorLauncher); ok {
				group.launchWith(ctx, &rt.actors)
				continue
			}
			worker.Launch(ctx)
		}
	})
}

// PrepareWorkers makes workers ready before the host admits traffic.
// It rolls back failed registration and shares initialization with Start.
func (rt *Runtime) PrepareWorkers(ctx context.Context) error {
	rt.launch(ctx)
	if rt.failure != nil {
		return rt.Stop(context.WithoutCancel(ctx))
	}
	return nil
}

// Start serves until the host calls Stop or the supplied context is canceled.
func (rt *Runtime) Start(ctx context.Context) error {
	if err := rt.PrepareWorkers(ctx); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return rt.Stop(context.WithoutCancel(ctx))
	case <-rt.done:
		return rt.result
	}
}

// Stop is idempotent and waits for the registered workers in reverse order.
func (rt *Runtime) Stop(ctx context.Context) error {
	rt.launch(ctx)
	rt.stop.Do(func() { go rt.shutdown(ctx) })
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-rt.done:
		return rt.result
	}
}

func (rt *Runtime) shutdown(ctx context.Context) {
	defer close(rt.done)
	if _, bounded := ctx.Deadline(); !bounded {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	rt.result = rt.failure
	for i := len(rt.workers) - 1; i >= 0; i-- {
		rt.result = errors.Join(rt.result, rt.workers[i].Shutdown(ctx))
	}
	rt.result = errors.Join(rt.result, rt.actors.shutdown())
}

// ErrClosed indicates that the worker is no longer accepting work.
var ErrClosed = errors.New("architecture worker closed")

func Wait(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ErrQueueFull means a nonblocking submission found no space.
var ErrQueueFull = errors.New("architecture mailbox full")
