package biz

import (
	"context"
	"time"

	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

// Fixed-width UTC timestamps preserve chronological order in a TEXT index.
const runClock = "2006-01-02T15:04:05.000000000Z"

// Closing an accepted job can wait behind other spaces on the single
// writer. Give the final receipt and its fallback the same bounded window
// as startup recovery, independent of the caller's remaining HTTP budget.
const receiptTimeout = 30 * time.Second

type SourceProgress struct {
	ID    string `json:"source"`
	State string `json:"state"`
}

// A stale completion never replaces an already settled history row. When
// advancing a checkpoint a mismatch must also roll back the publication.
func updateOneRun(n int64, err error) error {
	if err == nil && n != 1 {
		return invalid("本次更新的状态已改变，请重新加载更新记录")
	}
	return err
}

func (work *Workspace) settleReceipt(parent context.Context, write func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), receiptTimeout)
	defer cancel()
	return work.store.InTx(ctx, write)
}

func (work *Workspace) recoverRuns() error {
	return work.settleReceipt(context.Background(), func(ctx context.Context) error {
		if err := work.store.Q(ctx).RecoverRetry(ctx); err != nil {
			return err
		}
		if err := work.store.Q(ctx).RecoverFences(ctx); err != nil {
			return err
		}
		return work.store.Q(ctx).RecoverRuns(ctx, queries.RecoverRunsParams{
			FinishedAt:   time.Now().UTC().Format(runClock),
			ErrorSummary: "服务重启时更新尚未结束。已提交的批次继续有效，请重试以核对剩余内容。",
		})
	})
}

func (work *Workspace) checkpoint(ctx context.Context, run *Run) error {
	err := updateOneRun(ops.SpaceID(run.Space).ID(run.ID).
		ChangedCount(int64(run.Changed)).PublicationCount(int64(run.Publications)).
		WithdrawnCount(int64(run.Withdrawn)).CheckpointRun(ctx, work.store.Q(ctx)))
	if err == nil {
		run.Publications++
	}
	return err
}

func (work *Workspace) setPhase(ctx context.Context, run *Run, phase string) error {
	if err := updateOneRun(ops.SpaceID(run.Space).ID(run.ID).SetRunPhase(ctx, work.store.Q(ctx), phase)); err != nil {
		return err
	}
	run.Phase = phase
	return nil
}

func newRefreshRun(id, space, phase string) (Run, error) {
	state, err := domain.RefreshStep(domain.RefreshInitialState, domain.RefreshEventTriggerRefresh)
	return Run{ID: id, Space: space, Started: time.Now(), Phase: phase, State: state}, err
}

// Persist only the receipt, never the issuer's credentials. Promotion
// rechecks the current grant without consuming the initial event twice.
func (work *Workspace) admitRun(ctx context.Context, run Run, phase string) (Run, error) {
	promote := run.Phase == "queued"
	if promote {
		run.Phase = phase
	} else {
		var err error
		if run, err = newRefreshRun(run.ID, run.Space, phase); err != nil {
			return Run{}, err
		}
	}
	err := work.withSpaceGrant(ctx, run.Space, func(ctx context.Context) error {
		if promote {
			if err := updateOneRun(ops.SpaceID(run.Space).PromoteQueuedRun(ctx, work.store.Q(ctx), run.ID)); err != nil {
				return err
			}
		} else if err := work.store.Record(ctx, run, nil); err != nil || phase == "queued" {
			return err
		}
		return updateOneRun(ops.SpaceID(run.Space).BeginPublication(ctx, work.store.Q(ctx), run.ID))
	})
	return discardOnError(run, err)
}

func (work *Workspace) closeRun(ctx context.Context, run Run, failed []string) error {
	return work.settleReceipt(ctx, func(ctx context.Context) error {
		if err := ops.SpaceID(run.Space).EndPublication(ctx, work.store.Q(ctx), run.ID); err != nil {
			return err
		}
		return work.store.Record(ctx, run, failed)
	})
}
