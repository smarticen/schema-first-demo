package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"
	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
)

func (work *Workspace) Sync(ctx context.Context, id string, full bool) (Snapshot, int32, error) {
	initial, err := work.sources.GetSource(ctx, uuidFrom(id))
	if err != nil {
		return Snapshot{}, 0, err
	}
	if isRoot(initial) {
		batch, err := work.newBatch(ctx, initial.SpaceId)
		if err != nil {
			return Snapshot{}, 0, err
		}
		return batch.pull(ctx, initial, full)
	}
	var snap Snapshot
	var count int32
	var rejected error
	err = work.store.InTx(ctx, func(ctx context.Context) error {
		source, err := work.sources.GetSource(ctx, uuidFrom(id))
		if err != nil {
			return err
		}
		if err = work.check(ctx, source.SpaceId); err != nil {
			return err
		}
		snap, count, err = work.syncSource(ctx, source, full)
		if failure, ok := err.(rejectedInput); ok {
			rejected = failure.error
			return ops.ParentID(source.ID.String()).ExternalID("").ParentIssue(ctx, work.store.Q(ctx), encodeProblem(rejected))
		}
		return err
	})
	return snap, count, cmp.Or(err, rejected)
}
func uuidFrom(id string) uuid.UUID { value, _ := uuid.Parse(id); return value }

func skipSync(full bool, previous, next string) bool {
	return !full && previous == next
}

func (work *Workspace) syncSource(ctx context.Context, source *domain.Source, full bool) (Snapshot, int32, error) {
	if storedDocument(source) {
		snap, err := work.Read(ctx, source.SpaceId, source.ID.String(), source.SyncCursor)
		if err == nil && full {
			err = indexDraft(ctx, work.store, source.SpaceId, snap)
		}
		return snap, 0, err
	}
	snap, paused, err := work.observe(ctx, source)
	if err != nil || paused {
		return snap, 0, err
	}
	// Recording and clearing failures share the same transaction as the observation.
	if err = ops.ParentID(source.ID.String()).ResolveParentIssue(ctx, work.store.Q(ctx), ""); err != nil {
		return snap, 0, err
	}
	if skipSync(full, source.SyncCursor, snap.Cursor) {
		return snap, 0, work.finishInput(ctx, snap)
	}
	if snap.Asset != "" {
		if _, err := snap.Image(); err != nil {
			return snap, 0, rejectedInput{err}
		}
	}
	if err := work.store.Save(ctx, snap); err != nil {
		return snap, 0, err
	}
	source.SyncCursor = snap.Cursor
	_, err = work.sources.UpdateSource(ctx, source)
	if err == nil {
		err = work.markOutdated(ctx, source.SpaceId, snap)
	}
	return snap, 1, err
}

// A full rebuild can reuse the same observation, but A → B → A is a new
// occurrence. Reusing the original cursor could accidentally revive a review.
func (work *Workspace) observe(ctx context.Context, source *domain.Source) (Snapshot, bool, error) {
	config := source.Config
	stable := maps.Clone(config)
	delete(stable, "paused")
	raw, err := json.Marshal([]any{source.Name, source.SourceType, source.Tags, stable})
	if err != nil {
		return Snapshot{}, false, err
	}
	snap := Snapshot{Space: source.SpaceId, ID: source.ID.String(), Content: config["content"], Asset: config["asset"], Origin: config["url"], Name: source.Name, SourceType: source.SourceType, Attributes: maps.Clone(config)}
	if config["paused"] == "true" && source.SyncCursor == "" {
		return snap, true, nil
	}
	if strings.TrimSpace(snap.Content) == "" {
		return snap, false, rejectedInput{invalid("请导入来源正文")}
	}
	delete(snap.Attributes, "asset")
	delete(snap.Attributes, "content")
	identity := digest(string(raw))
	snap.Attributes["@observation"] = identity
	snap.Cursor = identity
	if source.SyncCursor != "" {
		previous, err := work.Read(ctx, snap.Space, snap.ID, source.SyncCursor)
		if err != nil {
			return snap, false, err
		}
		if config["paused"] == "true" || source.SourceType == "reference" && source.SyncCursor == "initial" {
			return previous, true, nil
		}
		if previous.Attributes["@observation"] == identity || previous.Cursor == identity {
			return previous, false, nil
		}
		snap.Cursor = digest(source.SyncCursor + "/" + identity)
	}
	snap.Latest = snap.Cursor
	return snap, false, nil
}
func (work *Workspace) History(ctx context.Context, space string, limit int) ([]Run, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		limit = 30
	}
	return work.store.History(ctx, space, limit)
}
func (work *Workspace) Retry(ctx context.Context, id string) (Run, int32, error) {
	return work.retry(ctx, id, false)
}

func (work *Workspace) retry(ctx context.Context, id string, background bool) (Run, int32, error) {
	space, ids, err := work.store.Failures(ctx, id)
	if err != nil {
		return Run{}, 0, err
	}
	count := len(ids)
	if count == 0 {
		return Run{}, 0, invalid("没有失败项")
	}
	if count > math.MaxInt32 {
		return Run{}, 0, invalid("重试项数量超过上限")
	}
	run, err := work.submitRefresh(ctx, space, true, ids, background)
	return run, int32(count), err
}
func (work *Workspace) Refresh(ctx context.Context, space string, full bool, ids []string) (Run, error) {
	return work.submitRefresh(ctx, space, full, ids, false)
}

func (work *Workspace) submitRefresh(ctx context.Context, space string, full bool, ids []string, background bool) (Run, error) {
	if work.compilations == nil {
		return Run{}, errRuntimeUnavailable
	}
	for {
		if err := work.check(ctx, space); err != nil {
			return Run{}, err
		}
		lease, fresh := work.acquire(space)
		if fresh {
			job := refreshJob{run: Run{ID: lease.id, Space: space}, ctx: context.WithoutCancel(ctx), full: full, ids: slices.Clone(ids), lease: lease}
			if !background {
				return work.dispatchRefresh(job)
			}
			receipt := lease.receipt
			go work.runBackground(job)
			return receipt.wait(ctx)
		}
		queued, accepted, err := work.queueRefresh(ctx, lease, space, full, ids)
		if accepted || err != nil {
			return queued, err
		}
		// Completion won the race during admission. Retry with a fresh grant check.
	}
}

// The application decides which outcome occurred. The graph alone decides
// which transition is legal for that outcome and the current receipt.
func refreshStatus(state string, interrupted, published, pending bool) (string, error) {
	event := domain.RefreshEventFinishSuccess
	if interrupted && !published {
		event = domain.RefreshEventFinishFailure
	} else if interrupted || pending {
		event = domain.RefreshEventFinishPartial
	}
	return domain.RefreshStep(state, event)
}

// Hold the space lease until the worker has finished the transaction, even if
// the caller stops waiting for its reply.
func (work *Workspace) refresh(worker context.Context, job refreshJob) (Run, error) {
	// Each successor has its own issuer and budget. Only a forced pipeline
	// shutdown can interrupt all of them after HTTP admission.
	ctx, cancel := context.WithTimeout(job.ctx, refreshBudget())
	defer cancel()
	stop := context.AfterFunc(worker, cancel)
	defer stop()
	run, err := work.admitRun(ctx, job.run, "sync")
	if err != nil {
		if job.run.Phase == "queued" {
			work.abandonRun(job.run, "补跑启动前权限或更新状态已变化。请重新核对后再试。")
		}
		job.lease.receipt.signal(Run{}, err)
		return Run{}, err
	}
	job.lease.receipt.signal(run, nil)
	failed, err := work.compile(ctx, &run, job.full, job.ids)
	if err != nil {
		run.Reason = problemMessage(err)
		failed = lo.CoalesceSliceOrEmpty(failed, []string{"*"})
	}
	slices.Sort(failed)
	failed = slices.Compact(failed)
	run.State, err = refreshStatus(run.State, err != nil, run.Publications > 0, len(failed) > 0)
	if err != nil {
		work.abandonRun(run, "更新记录的状态已变化，请重新核对。")
		return run, err
	}
	run.Failed = int32(min(len(failed), 1<<31-1))
	run.Finished = time.Now()
	if err := work.closeRun(ctx, run, failed); err != nil {
		work.abandonRun(run, "更新记录未能写入。已提交的批次继续有效，请重试以核对剩余内容。")
		return run, err
	}
	return run, nil
}

// The candidate being committed may contain no failed input. A disjoint
// component still being prepared is tracked separately in its checkpoint.
func mayRecordPublication(failed int) bool {
	return failed == 0
}

type refreshLease struct {
	gate    sync.Mutex
	id      string
	receipt *runReceipt
	queued  *refreshJob
}

// Caller holds the space gate. An incremental trigger must not promote two
// targeted retries into a global rebuild. The next request carries its
// own issuer, even if the previous issuer lost access during compilation.
func (lease *refreshLease) request(ctx context.Context, full bool, ids []string) {
	if lease.queued == nil {
		lease.queued = &refreshJob{lease: lease}
	}
	next := lease.queued
	next.ctx = context.WithoutCancel(ctx)
	if !full || ids != nil && len(ids) == 0 || next.full && next.ids == nil {
		return
	}
	next.full = true
	if ids == nil || slices.Contains(ids, "*") {
		next.ids = nil
		return
	}
	next.ids = append(next.ids, ids...)
	slices.Sort(next.ids)
	next.ids = slices.Compact(next.ids)
}

func (work *Workspace) release(space string, lease *refreshLease) {
	work.mu.Lock()
	defer work.mu.Unlock()
	if work.active[space] == lease {
		delete(work.active, space)
	}
}

func (work *Workspace) execute(worker context.Context, job refreshJob) (refreshResult, error) {
	defer work.release(job.run.Space, job.lease)
	var result refreshResult
	for {
		if err := worker.Err(); err != nil {
			return refreshResult{}, err
		}
		run, err := work.refresh(worker, job)
		if result.run.ID == "" {
			result = refreshResult{run: run, err: err}
		} else if err != nil {
			slog.Error("queued refresh failed", "space", job.run.Space, "run", job.run.ID, "err", err)
		}
		next := work.advance(job.run.Space, job.lease)
		if next == nil {
			return result, nil
		}
		job = *next
	}
}
