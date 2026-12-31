package biz

import (
	"context"
	"log/slog"
	"time"

	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"
)

func (work *Workspace) acquire(space string) (*refreshLease, bool) {
	work.mu.Lock()
	defer work.mu.Unlock()
	if previous := work.active[space]; previous != nil {
		return previous, false
	}
	lease := &refreshLease{id: uuid.NewString(), receipt: newReceipt()}
	work.active[space] = lease
	return lease, true
}

// Never hold the global registry lock while waiting on the database or a worker.
// The per-space gate serializes only handoff and admission, not compilation.
func (work *Workspace) queueRefresh(ctx context.Context, lease *refreshLease, space string, full bool, ids []string) (Run, bool, error) {
	lease.gate.Lock()
	defer lease.gate.Unlock()
	work.mu.Lock()
	current := work.active[space] == lease
	work.mu.Unlock()
	if !current {
		return Run{}, false, nil
	}
	if _, err := lease.receipt.wait(ctx); err != nil {
		if ctx.Err() != nil {
			return Run{}, false, ctx.Err()
		}
		// The current job failed to start. No publication is in flight.
		work.release(space, lease)
		return Run{}, false, nil
	}
	if lease.queued == nil {
		run, err := work.admitRun(ctx, Run{ID: uuid.NewString(), Space: space}, "queued")
		if err != nil {
			return Run{}, false, err
		}
		lease.queued = &refreshJob{lease: lease, run: run}
	} else if err := work.recheck(ctx, space); err != nil {
		return Run{}, false, err
	}
	lease.request(ctx, full, ids)
	return lease.queued.run, true, nil
}

func (work *Workspace) advance(space string, lease *refreshLease) *refreshJob {
	lease.gate.Lock()
	defer lease.gate.Unlock()
	next := lease.queued
	if next == nil {
		work.release(space, lease)
		return nil
	}
	lease.id = next.run.ID
	lease.receipt = newReceipt()
	lease.queued = nil
	return next
}

func (work *Workspace) abandonRun(run Run, reason string) {
	err := work.settleReceipt(context.Background(), func(ctx context.Context) error {
		q := work.store.Q(ctx)
		space := ops.SpaceID(run.Space)
		if err := space.RetryAbandonedRun(ctx, q, run.ID); err != nil {
			return err
		}
		if err := space.EndPublication(ctx, q, run.ID); err != nil {
			return err
		}
		return space.ID(run.ID).
			ErrorSummary(reason).FinishedAt(time.Now().UTC().Format(runClock)).AbandonRun(ctx, q)
	})
	if err != nil {
		slog.Error("refresh requires recovery", "space", run.Space, "run", run.ID, "err", err)
	}
}

// Even a kernel failure after acknowledgement must settle both outstanding
// receipts. The runner always releases its lease after its last write.
func (work *Workspace) abandonLease(space string, lease *refreshLease) {
	lease.gate.Lock()
	defer lease.gate.Unlock()
	work.release(space, lease)
	const why = "本次更新执行中断，请核对更新记录并重试。"
	work.abandonRun(Run{ID: lease.id, Space: space}, why)
	if lease.queued != nil {
		work.abandonRun(lease.queued.run, why)
	}
}
