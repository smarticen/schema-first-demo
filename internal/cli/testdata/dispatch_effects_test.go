package biz

import (
	"context"
	"errors"
	"testing"
	"time"

	frames "example.com/compute/api/frames/v1"
	"github.com/asynkron/protoactor-go/actor"
)

func TestWriterEffectReplacement(t *testing.T) {
	calls := 0
	e := RecorderEffects{AppendHandler: func(ctx context.Context, in *JournalCommand) error {
		calls++
		if in == nil {
			t.Fatal("missing data passed through to the writer")
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 100*time.Millisecond {
			t.Fatal("missing writer deadline")
		}
		<-ctx.Done()
		return nil // A late success cannot authorize a commit.
	}}
	if err := e.Append(t.Context(), nil); err == nil || calls != 0 {
		t.Fatalf("nil command: %v, %d calls", err, calls)
	}
	if err := e.Append(t.Context(), &JournalCommand{}); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
		t.Fatalf("writer ignored timeout: %v, %d calls", err, calls)
	}
}

func TestBoundEffectStage(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	missing := errors.New("missing lease")
	inspect := func(ctx context.Context, ref *frames.FramesBatchRef) (*frames.FramesBatchRef, error) {
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > 5*time.Second {
			return nil, errors.New("missing effect deadline")
		}
		if ref.Generation == 0 {
			return nil, missing
		}
		return ref, nil
	}
	compute := func(_ context.Context, ref *frames.FramesBatchRef) (*frames.FramesBatchRef, error) {
		ref.Length *= 2
		return ref, nil
	}
	effects := FramesInspectEffects{InspectHandler: inspect}
	props, pipe := NewFramesCoordinatorDispatch(effects.Inspect, compute)
	pid := system.Root.Spawn(props)
	defer func() {
		if _, err := actor.ResultWithContext(ctx, system.Root.PoisonFuture(pid)); err != nil {
			t.Error(err)
		}
		if err := pipe.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	for _, generation := range []uint64{0, 7} {
		in := &frames.FramesBatchRef{Generation: generation, Length: 4}
		result, err := actor.ResultWithContext(ctx, system.Root.RequestFuture(pid, in, 8*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if generation == 0 {
			if cause, ok := result.(error); !ok || !errors.Is(cause, missing) {
				t.Fatalf("lost effect failure: %v", result)
			}
		} else if out, ok := result.(*frames.FramesBatchRef); !ok || out.Length != 8 || in.Length != 4 {
			t.Fatalf("retry result %v, input %v", result, in)
		}
	}
}
