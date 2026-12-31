// Behavioral checks for the application workers. Supply additional tests for application kernels.

package domain

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/wiki/internal/workers"
)

func TestWorkerPipelineAdmissionBeforeLaunch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	q := newWorkerQueue[int](1)
	defer q.close()
	if err := q.send(ctx, 1, true); err != nil {
		t.Fatalf("first request: %v", err)
	}
	// A forwarding goroutine has received this item but the worker has
	// not started yet, so it still occupies the declared waiting slot.
	<-q.data
	if err := q.send(ctx, 2, true); !errors.Is(err, workers.ErrQueueFull) {
		t.Fatalf("over-admission: %v", err)
	}
	<-q.waiting
	if err := q.send(ctx, 3, true); err != nil {
		t.Fatalf("returned slot: %v", err)
	}
}

func TestWorkerPipelineFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stage := NewContextPipelineStage(4, 0, func(_ context.Context, v int) (int, error) { return v * 2, nil })
	if got := stage.Parallelism(); got != 1 {
		t.Fatalf("minimum parallelism: %d", got)
	}
	for i := 1; i <= 4; i++ {
		if err := stage.Submit(ctx, i); err != nil {
			t.Fatal(err)
		}
	}
	waiting := make(chan error, 1)
	go func() { waiting <- stage.Submit(ctx, 5) }()
	stage.Close()
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; !errors.Is(err, workers.ErrClosed) {
		t.Fatalf("blocked submit: %v", err)
	}
	for i := 1; i <= 4; i++ {
		got, err := stage.NextContext(ctx)
		if err != nil || got != i*2 {
			t.Fatalf("expected %d, got %d, %v", i*2, got, err)
		}
	}
	if _, err := stage.NextContext(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("end of pipeline: %v", err)
	}
}

func TestWorkerPipelineBatchResults(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	failed := errors.New("failed transform")
	running := make(chan struct{})
	stage := NewContextPipelineStage(3, 1, func(kernel context.Context, input *int) (int, error) {
		switch *input {
		case 0:
			close(running)
			<-kernel.Done()
			*input = 42
			return 0, kernel.Err()
		case 1:
			return 0, failed
		}
		return *input, nil
	})
	job, stop := context.WithCancel(ctx)
	defer stop()
	inputs := []int{0, 1, 2}
	if err := stage.Submit(job, &inputs[0]); err != nil {
		t.Fatal(err)
	}
	if err := workers.Wait(ctx, running); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(inputs); i++ {
		if err := stage.Submit(ctx, &inputs[i]); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	// An expired read must leave completed responses available for the next waiter.
	if _, err := stage.NextContext(job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := stage.NextContext(ctx); !errors.Is(err, context.Canceled) || inputs[0] != 42 {
		t.Fatalf("canceled input: %d, %v", inputs[0], err)
	}
	if _, err := stage.NextContext(ctx); !errors.Is(err, failed) {
		t.Fatalf("kernel failure: %v", err)
	}
	if got, err := stage.NextContext(ctx); got != 2 || err != nil {
		t.Fatalf("successful sibling: %d, %v", got, err)
	}
	if _, err := stage.NextContext(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("end of pipeline: %v", err)
	}
}

func TestWorkerPipelineConcurrentRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stage := NewContextPipelineStage(4, 4, func(_ context.Context, v int) (int, error) { return v * v, nil })
	if got := stage.Parallelism(); got != 4 {
		t.Fatalf("configured parallelism: %d", got)
	}
	rt := workers.NewRuntime()
	rt.Add(stage)
	started := make(chan error, 1)
	go func() { started <- rt.Start(ctx) }()
	var wg sync.WaitGroup
	for i := range 128 {
		wg.Go(func() {
			got, err := stage.Call(ctx, i)
			if err != nil || got != i*i {
				t.Errorf("call %d: got %d, %v", i, got, err)
			}
		})
	}
	wg.Wait()
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	if _, err := stage.Call(ctx, 2); !errors.Is(err, workers.ErrClosed) {
		t.Fatal(err)
	}
}

func TestWorkerPipelineCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	running := make(chan struct{})
	stage := NewContextPipelineStage(1, 1, func(kernel context.Context, v int) (int, error) {
		if v == 0 {
			close(running)
			<-kernel.Done()
			return 0, kernel.Err()
		}
		if v < 0 {
			panic("invalid input")
		}
		return v, nil
	})
	callCtx, cancelCall := context.WithCancel(ctx)
	defer cancelCall()
	result := make(chan error, 1)
	go func() { _, err := stage.Call(callCtx, 0); result <- err }()
	select {
	case <-running:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelCall()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel call: %v", err)
	}
	if _, err := stage.Call(ctx, -1); err == nil {
		t.Fatal("missing transform error")
	}
	if value, err := stage.Call(ctx, 2); value != 2 || err != nil {
		t.Fatalf("worker recovery: %d, %v", value, err)
	}
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

// A shutdown that runs out of time must also wake cooperative kernels with
// uncanceled callers. This includes batch jobs whose caller has already left.
func TestWorkerPipelineInterruptedDrain(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{}, 2)
	stage := NewContextPipelineStage(1, 2, func(kernel context.Context, n int) (int, error) {
		entered <- struct{}{}
		<-kernel.Done()
		return n, nil
	})
	if err := stage.Submit(ctx, 1); err != nil {
		t.Fatal(err)
	}
	called := make(chan error, 1)
	go func() { _, err := stage.Call(ctx, 2); called <- err }()
	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	stop, interrupt := context.WithCancel(ctx)
	interrupt()
	if err := stage.Shutdown(stop); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatalf("kernels still running: %v", err)
	}
	if _, err := stage.NextContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("batch: %v", err)
	}
	select {
	case err := <-called:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("call: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestWorkerPipelineReturnsInputAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	running := make(chan struct{})
	stage := NewContextPipelineStage(1, 1, func(ctx context.Context, value *int) (*int, error) {
		close(running)
		<-ctx.Done()
		*value = 41
		return value, nil
	})
	req, stop := context.WithCancel(ctx)
	defer stop()
	var n int
	done := make(chan error, 1)
	go func() { _, err := stage.Call(req, &n); done <- err }()
	select {
	case <-running:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stop()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || n != 41 {
			t.Fatalf("input still in use: n=%d, err=%v", n, err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := stage.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerPollerBoundAndDrain(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var scans, running, peak atomic.Int32
	ready, release := make(chan struct{}), make(chan struct{})
	cause := errors.New("temporary failure")
	results := make(map[int]bool)
	report := make(chan error, 1)
	worker := newPipelinePoller(time.Hour, 2, func(context.Context) ([]int, error) {
		scans.Add(1)
		return []int{1, 2, 3, 4}, nil
	}, func(ctx context.Context, n int) (int, error) {
		now := running.Add(1)
		defer running.Add(-1)
		if now >= 2 && peak.CompareAndSwap(0, now) {
			close(ready)
		}
		if now > 2 {
			t.Errorf("parallelism %d", now)
		}
		if err := workers.Wait(ctx, release); err != nil {
			return 0, err
		}
		if n == 2 {
			return 0, cause
		}
		return n, nil
	}, func(n int) { results[n] = true }, func(err error) { report <- err })
	worker.Launch(ctx)
	if err := workers.Wait(ctx, ready); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case err := <-report:
		if !errors.Is(err, cause) {
			t.Fatalf("batch failure: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := worker.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || results[2] || scans.Load() != 1 || running.Load() != 0 {
		t.Fatalf("checkpoints: %v, scans %d, running %d", results, scans.Load(), running.Load())
	}
}
