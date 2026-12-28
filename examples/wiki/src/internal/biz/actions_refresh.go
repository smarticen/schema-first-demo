package biz

import (
	"context"
	"time"

	refreshv1 "example.com/wiki/internal/biz/contracts/refresh"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (work *Workspace) TriggerRefresh(ctx context.Context, req *refreshv1.TriggerRefreshRequest) (*refreshv1.TriggerRefreshResponse, error) {
	run, err := work.Refresh(ctx, req.SpaceId, req.FullRebuild, nil)
	return &refreshv1.TriggerRefreshResponse{RunId: run.ID, State: run.State}, err
}
func (work *Workspace) ListRefreshRuns(ctx context.Context, req *refreshv1.ListRefreshRunsRequest) (*refreshv1.ListRefreshRunsResponse, error) {
	runs, err := work.History(ctx, req.SpaceId, int(req.PageSize))
	reply := &refreshv1.ListRefreshRunsResponse{}
	for _, run := range runs {
		entry := &refreshv1.RefreshRun{Id: run.ID, SpaceId: run.Space, Phase: run.Phase, State: run.State, ChangedCount: run.Changed, FailedCount: run.Failed, ErrorSummary: run.Reason, StartedAt: runTimestamp(run.Started)}
		if !run.Finished.IsZero() {
			entry.FinishedAt = runTimestamp(run.Finished)
		}
		reply.Runs = append(reply.Runs, entry)
	}
	return reply, err
}
func (work *Workspace) RetryFailedItems(ctx context.Context, req *refreshv1.RetryFailedItemsRequest) (*refreshv1.RetryFailedItemsResponse, error) {
	run, count, err := work.Retry(ctx, req.RunId)
	return &refreshv1.RetryFailedItemsResponse{RunId: run.ID, QueuedCount: count}, err
}

func runTimestamp(value time.Time) *refreshv1.Timestamp {
	stamp := timestamppb.New(value)
	return &refreshv1.Timestamp{Seconds: stamp.Seconds, Nanos: stamp.Nanos}
}
