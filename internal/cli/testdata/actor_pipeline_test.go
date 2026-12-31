package biz

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	mesh "example.com/multiparadigm/api/mesh/v1"
	"github.com/asynkron/protoactor-go/actor"
)

func TestShardedShutdownRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	newShards := func(done chan int) *ShardedRuntime[int, int] {
		return NewShardedRuntime[int, int](1, 1, func(int) string { return "one" },
			func(int) ActorKernel[int, int] { return &testCounterKernel{done: done} })
	}
	early := make(chan int, 1)
	before := newShards(early)
	wait, expire := context.WithTimeout(ctx, 10*time.Millisecond)
	defer expire()
	if err := before.Send(wait, 7); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("send without a PID: %v", err)
	}
	waiting := make(chan error, 1)
	go func() { waiting <- before.Send(ctx, 8) }()
	if err := before.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; !errors.Is(err, ErrArchClosed) {
		t.Fatalf("shutdown before launch: %v", err)
	}
	before.Launch(ctx)
	if before.standalone.system != nil || len(early) != 0 {
		t.Fatal("unused group spawned after shutdown")
	}

	// The first message waits on the unbuffered channel while the second
	// occupies the only user slot. No send can free the Poison slot.
	done := make(chan int)
	box := newShards(done)
	box.Launch(ctx)
	for range 2 {
		if err := box.Send(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}
	expired, stop := context.WithCancel(ctx)
	stop()
	retry := make(chan error, 2)
	for range 2 {
		go func() { retry <- box.Shutdown(expired) }()
	}
	for range 2 {
		select {
		case err := <-retry:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("shutdown: %v", err)
			}
		case <-ctx.Done():
			go func() { <-done; <-done }()
			t.Fatal("repeated shutdown blocked on a full mailbox")
		}
	}
	for want := 1; want <= 2; want++ {
		select {
		case got := <-done:
			if got != want {
				t.Errorf("want %d, got %d", want, got)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := box.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentSteps(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			started, err := TwinActorStep(TwinActorInitialState, TwinActorEventBegin)
			if err != nil || started != "running" {
				t.Errorf("start: %q, %v", started, err)
			}
			for _, args := range [][]string{nil, {"invalid"}, {"done", "idle"}} {
				state, err := TwinActorStep(started, "finish", args...)
				if err == nil || state != started {
					t.Errorf("ambiguous or invalid %v: %q, %v", args, state, err)
				}
			}
			want := []string{"idle", "done"}[i%2]
			state, err := TwinActorStep(started, "finish", want)
			if err != nil || state != want {
				t.Errorf("choose %s: %q, %v", want, state, err)
			}
			if state, err := TwinActorStep("done", "begin"); err == nil || state != "done" {
				t.Errorf("terminal: %q, %v", state, err)
			}
		})
	}
	wg.Wait()
}

// The first result arrives after a newer revision. While both are running,
// another request must still be able to read the coordinator's state.
func TestActorPipeline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	started, release, stale := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	unblock := sync.OnceFunc(func() { close(release) })
	stage := NewStreamProcessorPipeline(4, func(ctx context.Context, input *mesh.Signal) (*mesh.DocState, error) {
		if input.Value == 1 {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return &mesh.DocState{Version: input.Value}, nil
	})
	defer func() {
		unblock()
		if err := stage.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	props := NewTwinActorProps(func() actor.Actor {
		state := TwinActorInitialState
		var id string
		var version int64
		return actor.ReceiveFunc(func(c actor.Context) {
			switch job := c.Message().(type) {
			case *mesh.Ack:
				c.Respond(state)
			case *mesh.Signal:
				event := TwinActorEventBegin
				if state == TwinActorStateRunning {
					event = TwinActorEventRefresh
				}
				next, err := TwinActorStep(state, event)
				if err != nil {
					t.Error(err)
					return
				}
				err = stage.TryDispatch(c, 5*time.Second, job, func() bool {
					if id != job.Key || version != job.Value {
						stale <- struct{}{}
						return false
					}
					return true
				}, func(result *mesh.DocState, err error) {
					if err != nil {
						t.Error(err)
						return
					}
					state, err = TwinActorStep(state, TwinActorEventFinish, TwinActorStateDone)
					if err != nil {
						t.Error(err)
						return
					}
					c.Respond(result)
				})
				if err != nil {
					t.Error(err)
					return
				}
				id, version, state = job.Key, job.Value, next
			}
		})
	})
	root := system.Root
	pid := root.Spawn(props)
	defer func() {
		if err := root.PoisonFuture(pid).Wait(); err != nil {
			t.Error(err)
		}
	}()
	request := func(m any) any {
		t.Helper()
		res, err := actor.ResultWithContext(ctx, root.RequestFuture(pid, m, 5*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	root.Send(pid, &mesh.Signal{Key: "file", Value: 1})
	if err := archWait(ctx, started); err != nil {
		t.Fatal(err)
	}
	if got := request(&mesh.Ack{}); got != "running" {
		t.Fatal(got)
	}
	if out := request(&mesh.Signal{Key: "file", Value: 2}); out.(*mesh.DocState).Version != 2 {
		t.Fatal(out)
	}
	unblock()
	if err := archWait(ctx, stale); err != nil {
		t.Fatal("stale result did not reenter", err)
	}
	if got := request(&mesh.Ack{}); got != "done" {
		t.Fatal(got)
	}
}

func TestActorDispatchCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	entered, exit := make(chan int, 4), make(chan int, 4)
	stage := NewContextPipelineStage(3, 1, func(ctx context.Context, v int) (int, error) {
		entered <- v
		<-ctx.Done()
		exit <- v
		return 0, ctx.Err()
	})
	defer func() {
		if err := stage.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	replies := make(chan error, 4)
	props := NewTwinActorProps(func() actor.Actor {
		return actor.ReceiveFunc(func(c actor.Context) {
			if n, ok := c.Message().(int); ok {
				timeout := 5 * time.Second
				if n == 1 {
					timeout = 100 * time.Millisecond
				}
				err := stage.TryDispatch(c, timeout, n, func() bool { return true }, func(_ int, err error) { replies <- err })
				if err != nil {
					replies <- err
				}
			}
		})
	})
	root := system.Root
	pid := root.Spawn(props)
	read := func(ch <-chan int, want int) {
		t.Helper()
		select {
		case got := <-ch:
			if got != want {
				t.Fatalf("got %d, want %d", got, want)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	root.Send(pid, 1)
	read(entered, 1)
	read(exit, 1)
	select {
	case err := <-replies:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	root.Send(pid, 2)
	read(entered, 2)
	if err := root.PoisonFuture(pid).Wait(); err != nil {
		t.Fatal(err)
	}
	read(exit, 2)
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-replies:
		t.Fatalf("stopped instance applied result: %v", err)
	default:
	}
}
