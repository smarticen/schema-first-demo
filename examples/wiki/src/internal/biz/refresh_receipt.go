package biz

import (
	"context"
	"log/slog"
	"sync"

	"github.com/google/uuid"
)

// A caller can leave the HTTP request as soon as the header and the fence
// are durable. Coalesced requests share the same receipt even if they arrive
// while the pipeline is still waiting for capacity.
type runReceipt struct {
	once  sync.Once
	ready chan struct{}
	run   Run
	err   error
}

func newLease() *refreshLease {
	return &refreshLease{id: uuid.NewString(), receipt: &runReceipt{ready: make(chan struct{})}}
}

func (r *runReceipt) signal(run Run, err error) {
	r.once.Do(func() {
		r.run, r.err = run, err
		close(r.ready)
	})
}

func (r *runReceipt) wait(ctx context.Context) (Run, error) {
	select {
	case <-r.ready:
		return r.run, r.err
	case <-ctx.Done():
		return Run{}, ctx.Err()
	}
}

func (work *Workspace) dispatchRefresh(job refreshJob) (Run, error) {
	result, err := work.compilations.Call(job.ctx, job)
	if err != nil {
		job.lease.receipt.signal(Run{}, err)
		work.abandonLease(job.space, job.lease)
		return Run{}, err
	}
	return result.run, result.err
}

func (work *Workspace) runBackground(job refreshJob) {
	run, err := work.dispatchRefresh(job)
	if err != nil {
		slog.Error("refresh worker stopped", "space", job.space, "run", run.ID, "err", err)
	}
}
