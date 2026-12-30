package biz

import (
	"context"
	"log/slog"
	"time"

	gen "example.com/wiki/internal/biz"
	"github.com/google/uuid"
)

func (work *Workspace) acquire(space string) (*refreshLease, bool) {
	work.mu.Lock()
	defer work.mu.Unlock()
	if previous := work.active[space]; previous != nil {
		return previous, false
	}
	lease := newLease()
	work.active[space] = lease
	return lease, true
}

// Never hold the global registry lock while waiting on SQLite or a worker.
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
		run := Run{ID: uuid.NewString(), Space: space, Started: time.Now(), State: "running", Phase: "queued"}
		if err := work.reserveFollowUp(ctx, run); err != nil {
			return Run{}, false, err
		}
		lease.queued = &refreshRequest{reserved: run}
	} else if err := work.recheck(ctx, space); err != nil {
		return Run{}, false, err
	}
	lease.request(ctx, full, ids)
	return lease.queued.reserved, true, nil
}

// Persist the receipt, never the issuer's credentials. After a process
// restart the receipt becomes a retry under a new, current grant.
func (work *Workspace) reserveFollowUp(ctx context.Context, run Run) error {
	return work.withRunGrant(ctx, run.Space, func(ctx context.Context) error {
		return work.store.Record(ctx, run, nil)
	})
}

func (work *Workspace) advance(space string, lease *refreshLease) *refreshRequest {
	lease.gate.Lock()
	defer lease.gate.Unlock()
	next := lease.queued
	if next == nil {
		work.release(space, lease)
		return nil
	}
	lease.id = next.reserved.ID
	lease.receipt = &runReceipt{ready: make(chan struct{})}
	lease.queued = nil
	return next
}

func (work *Workspace) abandonRun(run Run, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), receiptTimeout)
	defer cancel()
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.store.Write(ctx, gen.QueryRetryAbandonedRun, run.ID, run.Space); err != nil {
			return err
		}
		if err := work.store.Write(ctx, gen.QueryEndPublication, run.Space, run.ID); err != nil {
			return err
		}
		return work.store.Write(ctx, gen.QueryAbandonRun, time.Now().UTC().Format(runClock), reason, run.ID, run.Space)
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
		work.abandonRun(lease.queued.reserved, why)
	}
}
