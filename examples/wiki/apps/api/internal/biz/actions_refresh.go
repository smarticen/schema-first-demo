package biz

import (
	"context"

	"example.com/wiki/internal/domain"
	refreshv1 "example.com/wiki/internal/domain/contracts/refresh"
)

func (work *Workspace) TriggerRefresh(ctx context.Context, req *refreshv1.TriggerRefreshRequest) (*refreshv1.TriggerRefreshResponse, error) {
	run, err := work.submitRefresh(ctx, req.SpaceId, req.FullRebuild, nil, req.Background)
	return &refreshv1.TriggerRefreshResponse{RunId: run.ID, State: run.State}, err
}
func (work *Workspace) ListRefreshRuns(ctx context.Context, req *refreshv1.ListRefreshRunsRequest) (*refreshv1.ListRefreshRunsResponse, error) {
	var runs []Run
	var hidden bool
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		runs, err = work.History(ctx, req.SpaceId, int(req.PageSize))
		if err != nil {
			return err
		}
		blocked, err := work.suspendedLibrary(ctx, req.SpaceId)
		hidden = len(blocked) > 0
		return err
	})
	if err != nil {
		return nil, err
	}
	reply := &refreshv1.ListRefreshRunsResponse{}
	for _, run := range runs {
		// Historical errors may quote titles from any suspended original.
		// Redact only the displayed message, preserving the retry inventory.
		if hidden && run.Reason != "" {
			run.Reason = "部分原件正在核对权限。暂不显示历史详情，请在知识治理中查看当前可处理的事项。"
		}
		entry := &refreshv1.RefreshRun{
			Id: run.ID, SpaceId: run.Space, Phase: run.Phase, State: run.State,
			ChangedCount: run.Changed, FailedCount: run.Failed, ErrorSummary: run.Reason, StartedAt: contractTimestamp(run.Started),
			WithdrawnCount: run.Withdrawn, PublicationCount: run.Publications,
			Unchanged: run.State == domain.RefreshStateSucceeded && run.Publications == 0,
		}
		for _, src := range run.Sources {
			if run.State != domain.RefreshStateRunning && src.State == domain.RefreshStateRunning {
				src.State = "interrupted"
			}
			entry.Sources = append(entry.Sources, &refreshv1.SourceProgress{SourceId: src.ID, State: src.State})
		}
		if !run.Finished.IsZero() {
			entry.FinishedAt = contractTimestamp(run.Finished)
		}
		reply.Runs = append(reply.Runs, entry)
	}
	return reply, nil
}

func (work *Workspace) RetryFailedItems(ctx context.Context, req *refreshv1.RetryFailedItemsRequest) (*refreshv1.RetryFailedItemsResponse, error) {
	run, count, err := work.retry(ctx, req.RunId, req.Background)
	return &refreshv1.RetryFailedItemsResponse{RunId: run.ID, QueuedCount: count}, err
}
