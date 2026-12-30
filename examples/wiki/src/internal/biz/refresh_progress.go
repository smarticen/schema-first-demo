package biz

import (
	"context"
	"sync"
	"time"

	gen "example.com/wiki/internal/biz"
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
func updateOneRun(ctx context.Context, db gen.Statements, statement gen.Statement, args ...any) error {
	result, err := db.Execute(ctx, statement, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return invalid("本次更新的状态已改变，请重新加载更新记录")
	}
	return nil
}

func (work *Workspace) recoverRuns() error {
	ctx, cancel := context.WithTimeout(context.Background(), receiptTimeout)
	defer cancel()
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.store.Write(ctx, gen.QueryRecoverRetry); err != nil {
			return err
		}
		if err := work.store.Write(ctx, gen.QueryRecoverFences); err != nil {
			return err
		}
		return work.store.Write(ctx, gen.QueryRecoverRuns, time.Now().UTC().Format(runClock),
			"服务重启时更新尚未结束。已提交的批次继续有效，请重试以核对剩余内容。")
	})
}

func (work *Workspace) checkpoint(ctx context.Context, run *Run) error {
	err := updateOneRun(ctx, work.store, gen.QueryCheckpointRun,
		run.Changed, run.Withdrawn, run.ID, run.Space, run.Publications)
	if err == nil {
		run.Publications++
	}
	return err
}

func (work *Workspace) setPhase(ctx context.Context, run *Run, phase string) error {
	if err := updateOneRun(ctx, work.store, gen.QuerySetRunPhase, phase, run.ID, run.Space); err != nil {
		return err
	}
	run.Phase = phase
	return nil
}

// Only IDs are stored here. Historical titles and paths can become private.
type progressWriter struct {
	mu  sync.Mutex
	run *Run
	db  gen.Statements
}

func (w *progressWriter) save(ctx context.Context) error {
	return updateOneRun(ctx, w.db, gen.QuerySetSourceProgress, string(definitionJSON(w.run.Sources)), w.run.ID, w.run.Space)
}

func (w *progressWriter) complete(ctx context.Context, i int, err error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	state := "succeeded"
	if err != nil {
		state = "failed"
	}
	w.run.Sources[i].State = state
	return w.save(ctx)
}

// Queue admission and publication start must both authorize the caller
// inside the transaction that creates or promotes the run receipt.
func (work *Workspace) withRunGrant(ctx context.Context, space string, action func(context.Context) error) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.check(ctx, space); err != nil {
			return err
		}
		return action(ctx)
	})
}

func (work *Workspace) startRun(ctx context.Context, run Run) error {
	return work.withRunGrant(ctx, run.Space, func(ctx context.Context) error {
		if run.Phase == "queued" {
			if err := updateOneRun(ctx, work.store, gen.QueryPromoteQueuedRun, run.ID, run.Space); err != nil {
				return err
			}
		} else if err := work.store.Record(ctx, run, nil); err != nil {
			return err
		}
		return updateOneRun(ctx, work.store, gen.QueryBeginPublication, run.ID, run.Space)
	})
}

func (work *Workspace) closeRun(ctx context.Context, run Run, failed []string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), receiptTimeout)
	defer cancel()
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.store.Write(ctx, gen.QueryEndPublication, run.Space, run.ID); err != nil {
			return err
		}
		return work.store.Record(ctx, run, failed)
	})
}
