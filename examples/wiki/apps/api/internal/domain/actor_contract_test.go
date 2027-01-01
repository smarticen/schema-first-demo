package domain

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/internal/workers"
)

// Exercise the same registration signature and Runtime used by Workspace.
// The handler must run with the caller's context and return its actual result.
func checkWriterActor[C any](t *testing.T, register func(*workers.Runtime,
	func(context.Context, *C) error) func(context.Context, *C) error,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	type transactionKey struct{}
	cmd := new(C)
	ctx = context.WithValue(ctx, transactionKey{}, cmd)
	rejected := errors.New("write rejected")
	var calls atomic.Int32
	rt := workers.NewRuntime()
	send := register(rt, func(writeCtx context.Context, got *C) error {
		if got != cmd || writeCtx.Value(transactionKey{}) != cmd {
			t.Error("lost command or caller transaction")
		}
		if calls.Add(1) == 1 {
			return rejected
		}
		return nil
	})
	if err := rt.PrepareWorkers(ctx); err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(ctx)
	if err := send(ctx, nil); err == nil {
		t.Fatal("accepted nil command")
	}
	stale, stop := context.WithCancel(ctx)
	stop()
	if err := send(stale, cmd); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled command: %v", err)
	}
	if err := send(ctx, cmd); !errors.Is(err, rejected) {
		t.Fatalf("missing write error: %v", err)
	}
	if err := send(ctx, cmd); err != nil {
		t.Fatalf("next command: %v", err)
	}
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := send(ctx, cmd); !errors.Is(err, workers.ErrClosed) {
		t.Fatalf("send after stop: %v", err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("got %d writes, want exactly two", n)
	}
}
