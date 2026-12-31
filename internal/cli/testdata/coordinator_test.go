package biz

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	frames "example.com/compute/api/frames/v1"
	"github.com/asynkron/protoactor-go/actor"
)

// The CLI fixture declares one waiting slot. The underlying Proto.Actor
// ring must never overwrite that slot or admit a second waiting request.
func TestNativeMailboxCapacity(t *testing.T) {
	for _, n := range []int{1, 3} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		system := actor.NewActorSystem()
		root := system.Root
		entered, unblock := make(chan struct{}), make(chan struct{})
		delivered := make(chan int, n+1)
		producer := func() actor.Actor {
			return actor.ReceiveFunc(func(c actor.Context) {
				if number, ok := c.Message().(int); ok {
					if number == 0 {
						close(entered)
						_ = archWait(ctx, unblock)
						return
					}
					delivered <- number
				}
			})
		}
		props := NewFramesCoordinatorProps(producer)
		if n != 1 {
			props = actor.PropsFromProducer(producer, actor.WithMailbox(limitedMailbox(n)))
		}
		pid := root.Spawn(props)
		root.Send(pid, 0)
		if err := archWait(ctx, entered); err != nil {
			cancel()
			t.Fatal(err)
		}
		for i := 1; i <= n; i++ {
			root.Send(pid, i)
		}
		sent := make(chan struct{})
		go func() {
			root.Send(pid, n+1)
			close(sent)
		}()
		select {
		case <-sent:
			t.Errorf("capacity %d: accepted extra message", n)
		case <-time.After(20 * time.Millisecond):
		}
		close(unblock)
		for want := 1; want <= n+1; want++ {
			select {
			case got := <-delivered:
				if got != want {
					t.Errorf("capacity %d: got %d, want %d", n, got, want)
				}
			case <-ctx.Done():
				cancel()
				t.Fatalf("capacity %d: missed message %d", n, want)
			}
		}
		if _, err := actor.ResultWithContext(ctx, root.PoisonFuture(pid)); err != nil {
			cancel()
			t.Fatal(err)
		}
		cancel()
		system.Shutdown()
	}
}

type failingCloser struct{ actor.Actor }

func (failingCloser) Close() error { return errors.New("cannot restart this instance") }

// Both exhaustion and failed cleanup during restart stop a suspended mailbox.
// A pending Poison must return even when termination skips the Stop message.
func TestNativeStopBudget(t *testing.T) {
	t.Run("exhausted", func(t *testing.T) { checkNativeStop(t, false) })
	t.Run("cleanup", func(t *testing.T) { checkNativeStop(t, true) })
}

func checkNativeStop(t *testing.T, failClose bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	root := system.Root
	entered, release, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{})
	props := actor.PropsFromProducer(func() actor.Actor {
		receiver := actor.ReceiveFunc(func(c actor.Context) {
			switch n := c.Message().(type) {
			case int:
				switch n {
				case -1:
					panic("restart")
				case 0:
					close(entered)
					_ = archWait(ctx, release)
					panic("stop")
				default:
					t.Errorf("processed queued request after stop")
				}
			case *actor.Stopped:
				close(stopped)
			}
		})
		if failClose {
			return failingCloser{receiver}
		}
		return receiver
	}, actor.WithGuardian(actor.NewOneForOneStrategy(1, time.Minute, actor.DefaultDecider)), actor.WithMailbox(limitedMailbox(2)))
	pid := root.Spawn(props)
	if !failClose {
		root.Send(pid, -1)
	}
	root.Send(pid, 0)
	if err := archWait(ctx, entered); err != nil {
		t.Fatal(err)
	}
	root.Send(pid, 1)
	root.Send(pid, 2)
	done := make(chan error, 1)
	go func() {
		_, err := actor.ResultWithContext(ctx, root.PoisonFuture(pid))
		done <- err
	}()
	select {
	case <-done:
		t.Fatal("expected a full mailbox")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := archWait(ctx, stopped); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sender still blocked after guardian stopped actor")
	}
}

func TestCoordinator(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	root := system.Root
	started, release := make(chan struct{}), make(chan struct{})
	stopping, finished := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	cause := errors.New("invalid input")
	// Only the two transforms are supplied by the application.
	inspect := func(ctx context.Context, input *frames.FramesBatchRef) (*frames.FramesBatchRef, error) {
		switch input.Generation {
		case 1:
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case 3:
			return nil, cause
		case 5:
			close(stopping)
			<-ctx.Done()
			close(finished)
			return nil, ctx.Err()
		}
		input.Length++
		return input, nil
	}
	compute := func(_ context.Context, input *frames.FramesBatchRef) (*frames.FramesBatchRef, error) {
		input.Length *= 2
		return input, nil
	}
	props, pipe := NewFramesCoordinatorDispatch(inspect, compute)
	defer func() {
		unblock()
		if err := pipe.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	pid := root.Spawn(props)
	request := func(generation uint64) actor.Future {
		return root.RequestFuture(pid, &frames.FramesBatchRef{Generation: generation, Length: 10}, 8*time.Second)
	}
	receive := func(f actor.Future) any {
		t.Helper()
		v, err := actor.ResultWithContext(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	check := func(generation uint64) {
		t.Helper()
		out := receive(request(generation))
		v, ok := out.(*frames.FramesBatchRef)
		if !ok || v.Generation != generation || v.Length != 22 {
			t.Fatalf("generation %d: %v", generation, out)
		}
	}
	old := request(1)
	if err := archWait(ctx, started); err != nil {
		t.Fatal(err)
	}
	check(2)
	if got := receive(old); got != ErrArchSuperseded {
		t.Fatalf("old reply: %v", got)
	}
	unblock()
	if got := receive(request(3)); got != cause {
		t.Fatalf("lost failure: %v", got)
	}
	check(4)
	pending := request(5)
	if err := archWait(ctx, stopping); err != nil {
		t.Fatal(err)
	}
	if err := root.PoisonFuture(pid).Wait(); err != nil {
		t.Fatal(err)
	}
	if got := receive(pending); got != ErrArchClosed {
		t.Fatalf("stop reply: %v", got)
	}
	if err := archWait(ctx, finished); err != nil {
		t.Fatal(err)
	}
}
