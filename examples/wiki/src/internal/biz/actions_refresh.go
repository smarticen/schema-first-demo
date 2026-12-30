package biz

import (
	"context"
	"time"

	refreshv1 "example.com/wiki/internal/biz/contracts/refresh"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (work *Workspace) TriggerRefresh(ctx context.Context, req *refreshv1.TriggerRefreshRequest) (*refreshv1.TriggerRefreshResponse, error) {
	run, err := work.submitRefresh(ctx, req.SpaceId, req.FullRebuild, nil, req.Background)
	return &refreshv1.TriggerRefreshResponse{RunId: run.ID, State: run.State}, err
}
func (work *Workspace) ListRefreshRuns(ctx context.Context, req *refreshv1.ListRefreshRunsRequest) (*refreshv1.ListRefreshRunsResponse, error) {
	runs, err := work.visibleRuns(ctx, req.SpaceId, int(req.PageSize))
	if err != nil {
		return nil, err
	}
	reply := &refreshv1.ListRefreshRunsResponse{}
	for _, run := range runs {
		entry := &refreshv1.RefreshRun{
			Id: run.ID, SpaceId: run.Space, Phase: run.Phase, State: run.State,
			ChangedCount: run.Changed, FailedCount: run.Failed, ErrorSummary: run.Reason, StartedAt: runTimestamp(run.Started),
			WithdrawnCount: run.Withdrawn, PublicationCount: run.Publications,
			Unchanged: run.State == "succeeded" && run.Publications == 0,
		}
		for _, src := range run.Sources {
			if run.State != "running" && src.State == "running" {
				src.State = "interrupted"
			}
			entry.Sources = append(entry.Sources, &refreshv1.SourceProgress{SourceId: src.ID, State: src.State})
		}
		if !run.Finished.IsZero() {
			entry.FinishedAt = runTimestamp(run.Finished)
		}
		reply.Runs = append(reply.Runs, entry)
	}
	return reply, nil
}

// Historical error messages can quote page titles or paths, and the stored
// summaries are not linked to every referenced original. Withhold the free
// text during an access review while retaining the internal retry inventory.
func (work *Workspace) visibleRuns(ctx context.Context, space string, limit int) ([]Run, error) {
	var runs []Run
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		saved, err := work.History(ctx, space, limit)
		if err != nil {
			return err
		}
		blocked, err := work.suspendedLibrary(ctx, space)
		if err != nil {
			return err
		}
		runs = saved
		if len(blocked) > 0 {
			for i := range runs {
				if runs[i].Reason != "" {
					runs[i].Reason = "部分原件正在核对权限。暂不显示历史详情，请在知识治理中查看当前可处理的事项。"
				}
			}
		}
		return nil
	})
	return runs, err
}

func (work *Workspace) RetryFailedItems(ctx context.Context, req *refreshv1.RetryFailedItemsRequest) (*refreshv1.RetryFailedItemsResponse, error) {
	run, count, err := work.retry(ctx, req.RunId, req.Background)
	return &refreshv1.RetryFailedItemsResponse{RunId: run.ID, QueuedCount: count}, err
}

func runTimestamp(value time.Time) *refreshv1.Timestamp {
	stamp := timestamppb.New(value)
	return &refreshv1.Timestamp{Seconds: stamp.Seconds, Nanos: stamp.Nanos}
}
