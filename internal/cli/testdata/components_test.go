package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.org/host/batch"
	"example.org/host/contracts"
	"example.org/host/workers"
	"github.com/asynkron/protoactor-go/actor"
)

type host struct{ worker components.ArchWorker }

func (h host) RegisterArchitecture(rt *components.ArchRuntime) { rt.Add(h.worker) }

func TestHost(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	effects := components.CatalogEffects{ReadHandler: func(_ context.Context, ref *batch.ScanBatchRef) (*contracts.Receipt, error) {
		return &contracts.Receipt{Size: ref.Length}, nil
	}}
	step := func(_ context.Context, ref *batch.ScanBatchRef) (*batch.ScanBatchRef, error) {
		ref.Length++
		return ref, nil
	}
	props, pipe := components.NewScanCoordinatorDispatch(step, step)
	rt := components.NewArchRuntime(host{pipe})
	done := make(chan error, 1)
	go func() { done <- rt.Start(ctx) }()
	system := actor.NewActorSystem()
	defer system.Shutdown()
	pid := system.Root.Spawn(props)
	input := &batch.ScanBatchRef{Length: 1}
	raw, err := actor.ResultWithContext(ctx, system.Root.RequestFuture(pid, input, 5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := effects.ComposeInspect(ctx, raw.(*batch.ScanBatchRef))
	if err != nil || receipt.GetSize() != 3 || input.Length != 1 {
		t.Fatalf("input %v, result %v: %v", input, receipt, err)
	}
	if _, err := actor.ResultWithContext(ctx, system.Root.PoisonFuture(pid)); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := pipe.Call(ctx, input); !errors.Is(err, components.ErrArchClosed) {
		t.Fatalf("after Stop: %v", err)
	}
}
