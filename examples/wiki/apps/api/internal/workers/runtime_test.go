package workers

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

type testWorkerOwner struct{ order []int }
type testWorkerStage struct {
	owner *testWorkerOwner
	id    int
}

func (o *testWorkerOwner) RegisterWorkers(rt *Runtime) {
	rt.Add(testWorkerStage{o, 1})
	rt.Add(testWorkerStage{o, 2})
}

func (w testWorkerStage) Launch(context.Context) {
	w.owner.order = append(w.owner.order, w.id)
}

func (w testWorkerStage) Shutdown(context.Context) error {
	w.owner.order = append(w.owner.order, -w.id)
	return nil
}

func TestWorkerLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	owner := &testWorkerOwner{}
	rt := NewRuntime(owner)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := rt.Start(ctx); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if err := rt.Stop(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	want := []int{1, 2, -2, -1}
	if len(owner.order) != len(want) {
		t.Fatalf("lifecycle: %v", owner.order)
	}
	for i, id := range want {
		if owner.order[i] != id {
			t.Fatalf("lifecycle: %v", owner.order)
		}
	}
	failed := &testWorkerOwner{}
	broken := NewRuntime(failed)
	cause := errors.New("registration failed")
	broken.Fail(cause)
	if err := broken.PrepareWorkers(ctx); !errors.Is(err, cause) {
		t.Fatalf("preparation failure: %v", err)
	}
	if err := broken.Start(ctx); !errors.Is(err, cause) {
		t.Fatalf("startup failure: %v", err)
	}
	if len(failed.order) != len(want) {
		t.Fatalf("rollback: %v", failed.order)
	}
	for i, id := range want {
		if failed.order[i] != id {
			t.Fatalf("rollback: %v", failed.order)
		}
	}
}

type testCounterKernel struct {
	done    chan int
	release <-chan struct{}
}

func (k *testCounterKernel) Init() int { return 0 }

func (k *testCounterKernel) Handle(_ context.Context, state int, delta int) int {
	if delta < 0 {
		panic("invalid command")
	}
	next := state + delta
	k.done <- next
	if k.release != nil {
		<-k.release
	}
	return next
}

func TestWorkerSingleWriterIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan int, 3)
	sup := Supervisor(3, 10)
	actor := NewActorRuntime[int, int](&testCounterKernel{done: done}, 3)
	rt := NewRuntime()
	rt.Supervise(sup, actor)
	if err := rt.PrepareWorkers(ctx); err != nil {
		t.Fatal(err)
	}
	if actor.pid == nil {
		t.Fatal("missing PID after preparation")
	}
	started := make(chan error, 1)
	go func() { started <- rt.Start(ctx) }()
	for delta := 1; delta <= 3; delta++ {
		if err := actor.Send(ctx, delta); err != nil {
			t.Fatal(err)
		}
	}
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	if err := actor.Send(ctx, 4); !errors.Is(err, ErrClosed) {
		t.Fatalf("post-shutdown send: %v", err)
	}
	for _, want := range []int{1, 3, 6} {
		select {
		case got := <-done:
			if got != want {
				t.Fatalf("state: want %d, got %d", want, got)
			}
		default:
			t.Fatalf("accepted message lost, wanted %d", want)
		}
	}
}

func TestWorkerRestartBudget(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan int, 4)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	box := NewActorRuntime[int, int](&testCounterKernel{done: done, release: release}, 5)
	rt := NewRuntime()
	rt.Supervise(Supervisor(1, 60), box)
	other := NewActorRuntime[int, int](&testCounterKernel{done: make(chan int, 1)}, 1)
	rt.Supervise(Supervisor(3, 60), other)
	rt.launch(ctx)
	if box.root != other.root || box.root == nil {
		t.Fatal("expected a shared Proto.Actor system")
	}
	for _, msg := range []int{2, -1, 3, -1, 9} {
		if err := box.Send(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	unblock()
	if err := Wait(ctx, box.stopped.Done()); err != nil {
		t.Fatal(err)
	}
	if len(done) != 2 || <-done != 2 || <-done != 5 {
		t.Fatal("expected retained state, one restart, no replay and then stop")
	}
	if err := box.Send(ctx, 4); !errors.Is(err, ErrClosed) {
		t.Fatalf("post-failure: %v", err)
	}
	if err := other.Send(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx); !errors.Is(err, ErrActorStopped) {
		t.Fatalf("lost stop cause: %v", err)
	}
	if other.state != 7 {
		t.Fatal("unrelated actor stopped or its state leaked")
	}
}

// Hold the first turn in Receive and occupy the sole waiting slot.
func testFullMailbox(t *testing.T, ctx context.Context, dropNewest bool) (*ActorRuntime[int, int], func()) {
	t.Helper()
	done, release := make(chan int, 1), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	box := NewActorRuntime[int, int](&testCounterKernel{done: done, release: release}, 1)
	box.dropNewest = dropNewest
	rt := NewRuntime()
	rt.Supervise(Supervisor(3, 10), box)
	rt.launch(ctx)
	if err := box.Send(ctx, 0); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := box.Send(ctx, 7); err != nil {
		t.Fatal(err)
	}
	return box, func() {
		unblock()
		if err := rt.Stop(ctx); err != nil {
			t.Fatal(err)
		}
		if len(done) != 1 || <-done != 7 {
			t.Fatal("expected only the accepted message")
		}
	}
}

func TestWorkerBoundedCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	box, drain := testFullMailbox(t, ctx, false)
	wait, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	defer stop()
	if err := box.Send(wait, 8); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("admission: %v", err)
	}
	drain()
}

func TestWorkerRejectNewest(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	actor, drain := testFullMailbox(t, ctx, true)
	var senders sync.WaitGroup
	for range 16 {
		senders.Go(func() {
			if err := actor.Send(ctx, 1); !errors.Is(err, ErrQueueFull) {
				t.Errorf("full mailbox: %v", err)
			}
		})
	}
	senders.Wait()
	drain()
	if err := actor.Send(ctx, 1); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestWorkerWriteAcknowledgement(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	type key struct{}
	started, release := make(chan struct{}), make(chan struct{})
	cause := errors.New("write failed")
	var calls []int32
	write := writeKernel[*wrapperspb.Int32Value](func(ctx context.Context, value *wrapperspb.Int32Value) error {
		if ctx.Value(key{}) != "tx" {
			t.Error("lost request context")
		}
		calls = append(calls, value.Value)
		switch value.Value {
		case 1:
			return cause
		case 2:
			close(started)
			<-ctx.Done()
			<-release
			return ctx.Err()
		case 4:
			panic("write panic")
		}
		return nil
	})
	box := NewActorRuntime(write, 2)
	rt := NewRuntime()
	rt.Supervise(Supervisor(3, 60), box)
	rt.launch(ctx)
	call := acknowledgedWriter(box)
	tx := context.WithValue(ctx, key{}, "tx")
	if err := call(tx, wrapperspb.Int32(1)); !errors.Is(err, cause) {
		t.Fatalf("failure: %v", err)
	}
	active, stop := context.WithCancel(tx)
	defer stop()
	reply := make(chan error, 1)
	go func() { reply <- call(active, wrapperspb.Int32(2)) }()
	if err := Wait(ctx, started); err != nil {
		t.Fatal(err)
	}
	queued, abandon := context.WithTimeout(tx, 10*time.Millisecond)
	defer abandon()
	if err := call(queued, wrapperspb.Int32(3)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued: %v", err)
	}
	stop()
	select {
	case <-reply:
		t.Error("caller reclaimed a transaction before handler exit")
	case <-time.After(10 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-reply:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := call(tx, wrapperspb.Int32(4)); err == nil {
		t.Fatal("panic acknowledged as success")
	}
	if err := call(tx, wrapperspb.Int32(5)); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 || calls[0] != 1 || calls[1] != 2 || calls[2] != 4 || calls[3] != 5 {
		t.Fatalf("unexpected replay or canceled write: %v", calls)
	}
	if err := call(tx, wrapperspb.Int32(6)); !errors.Is(err, ErrClosed) {
		t.Fatalf("post-stop: %v", err)
	}
}

func TestWorkerQueuedWriteOnForcedStop(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	defer unblock.Do(func() { close(release) })
	write := writeKernel[*wrapperspb.Int32Value](func(_ context.Context, value *wrapperspb.Int32Value) error {
		if value.Value != 1 {
			t.Error("queued transaction escaped shutdown")
			return nil
		}
		close(started)
		<-release
		return nil
	})
	box := NewActorRuntime(write, 1)
	rt := NewRuntime()
	rt.Supervise(Supervisor(1, 60), box)
	other := NewActorRuntime[int, int](&testCounterKernel{done: make(chan int, 1)}, 1)
	rt.Supervise(Supervisor(3, 60), other)
	rt.launch(ctx)
	if box.root != other.root || box.root == nil {
		t.Fatal("expected a shared Proto.Actor system")
	}
	call := acknowledgedWriter(box)
	active, queued := make(chan error, 1), make(chan error, 1)
	go func() { active <- call(ctx, wrapperspb.Int32(1)) }()
	if err := Wait(ctx, started); err != nil {
		t.Fatal(err)
	}
	go func() { queued <- call(ctx, wrapperspb.Int32(2)) }()
	for box.slots.TryAcquire(1) {
		box.slots.Release(1)
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(time.Millisecond)
	}
	stop, abort := context.WithCancel(ctx)
	abort()
	if err := rt.Stop(stop); !errors.Is(err, context.Canceled) {
		t.Fatalf("stop: %v", err)
	}
	select {
	case err := <-queued:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("queued: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("queued transaction was never released")
	}
	select {
	case <-active:
		t.Fatal("handler still owns the active transaction")
	default:
	}
	unblock.Do(func() { close(release) })
	if err := Wait(ctx, box.stopped.Done()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-active:
	case <-ctx.Done():
		t.Fatal("active transaction was never released")
	}
}
