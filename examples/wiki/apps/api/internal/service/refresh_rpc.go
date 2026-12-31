package service

import (
	context "context"
	v1 "example.com/wiki/api/refresh/v1"
	refresh "example.com/wiki/internal/domain/contracts/refresh"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
)

func decodeRefreshService_Timestamp(src *timestamppb.Timestamp) (*refresh.Timestamp, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.Timestamp)
	{
		v := src.Seconds
		dst.Seconds = v
	}
	{
		v := src.Nanos
		dst.Nanos = v
	}
	return dst, nil
}
func encodeRefreshService_Timestamp(src *refresh.Timestamp) (*timestamppb.Timestamp, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(timestamppb.Timestamp)
	{
		v := src.Seconds
		dst.Seconds = v
	}
	{
		v := src.Nanos
		dst.Nanos = v
	}
	return dst, nil
}
func decodeRefreshService_ListRefreshRunsRequest(src *v1.ListRefreshRunsRequest) (*refresh.ListRefreshRunsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.ListRefreshRunsRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageSize
		dst.PageSize = v
	}
	return dst, nil
}
func encodeRefreshService_ListRefreshRunsRequest(src *refresh.ListRefreshRunsRequest) (*v1.ListRefreshRunsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListRefreshRunsRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.PageSize
		dst.PageSize = v
	}
	return dst, nil
}
func decodeRefreshService_ListRefreshRunsResponse(src *v1.ListRefreshRunsResponse) (*refresh.ListRefreshRunsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.ListRefreshRunsResponse)
	{
		if src.Runs != nil {
			dst.Runs = make([]*refresh.RefreshRun, len(src.Runs))
			for k, value := range src.Runs {
				v, err := decodeRefreshService_RefreshRun(value)
				if err != nil {
					return nil, err
				}
				dst.Runs[k] = v
			}
		}
	}
	return dst, nil
}
func encodeRefreshService_ListRefreshRunsResponse(src *refresh.ListRefreshRunsResponse) (*v1.ListRefreshRunsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListRefreshRunsResponse)
	{
		if src.Runs != nil {
			dst.Runs = make([]*v1.RefreshRun, len(src.Runs))
			for k, value := range src.Runs {
				v, err := encodeRefreshService_RefreshRun(value)
				if err != nil {
					return nil, err
				}
				dst.Runs[k] = v
			}
		}
	}
	return dst, nil
}
func decodeRefreshService_RefreshRun(src *v1.RefreshRun) (*refresh.RefreshRun, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.RefreshRun)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Phase
		dst.Phase = v
	}
	{
		v := src.State
		dst.State = v
	}
	{
		v := src.ChangedCount
		dst.ChangedCount = v
	}
	{
		v := src.FailedCount
		dst.FailedCount = v
	}
	{
		v := src.ErrorSummary
		dst.ErrorSummary = v
	}
	{
		v, err := decodeRefreshService_Timestamp(src.StartedAt)
		if err != nil {
			return nil, err
		}
		dst.StartedAt = v
	}
	{
		v, err := decodeRefreshService_Timestamp(src.FinishedAt)
		if err != nil {
			return nil, err
		}
		dst.FinishedAt = v
	}
	{
		v := src.WithdrawnCount
		dst.WithdrawnCount = v
	}
	{
		v := src.PublicationCount
		dst.PublicationCount = v
	}
	{
		v := src.Unchanged
		dst.Unchanged = v
	}
	{
		if src.Sources != nil {
			dst.Sources = make([]*refresh.SourceProgress, len(src.Sources))
			for k, value := range src.Sources {
				v, err := decodeRefreshService_SourceProgress(value)
				if err != nil {
					return nil, err
				}
				dst.Sources[k] = v
			}
		}
	}
	return dst, nil
}
func encodeRefreshService_RefreshRun(src *refresh.RefreshRun) (*v1.RefreshRun, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RefreshRun)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Phase
		dst.Phase = v
	}
	{
		v := src.State
		dst.State = v
	}
	{
		v := src.ChangedCount
		dst.ChangedCount = v
	}
	{
		v := src.FailedCount
		dst.FailedCount = v
	}
	{
		v := src.ErrorSummary
		dst.ErrorSummary = v
	}
	{
		v, err := encodeRefreshService_Timestamp(src.StartedAt)
		if err != nil {
			return nil, err
		}
		dst.StartedAt = v
	}
	{
		v, err := encodeRefreshService_Timestamp(src.FinishedAt)
		if err != nil {
			return nil, err
		}
		dst.FinishedAt = v
	}
	{
		v := src.WithdrawnCount
		dst.WithdrawnCount = v
	}
	{
		v := src.PublicationCount
		dst.PublicationCount = v
	}
	{
		v := src.Unchanged
		dst.Unchanged = v
	}
	{
		if src.Sources != nil {
			dst.Sources = make([]*v1.SourceProgress, len(src.Sources))
			for k, value := range src.Sources {
				v, err := encodeRefreshService_SourceProgress(value)
				if err != nil {
					return nil, err
				}
				dst.Sources[k] = v
			}
		}
	}
	return dst, nil
}
func decodeRefreshService_RetryFailedItemsRequest(src *v1.RetryFailedItemsRequest) (*refresh.RetryFailedItemsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.RetryFailedItemsRequest)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.Background
		dst.Background = v
	}
	return dst, nil
}
func encodeRefreshService_RetryFailedItemsRequest(src *refresh.RetryFailedItemsRequest) (*v1.RetryFailedItemsRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RetryFailedItemsRequest)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.Background
		dst.Background = v
	}
	return dst, nil
}
func decodeRefreshService_RetryFailedItemsResponse(src *v1.RetryFailedItemsResponse) (*refresh.RetryFailedItemsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.RetryFailedItemsResponse)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.QueuedCount
		dst.QueuedCount = v
	}
	return dst, nil
}
func encodeRefreshService_RetryFailedItemsResponse(src *refresh.RetryFailedItemsResponse) (*v1.RetryFailedItemsResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RetryFailedItemsResponse)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.QueuedCount
		dst.QueuedCount = v
	}
	return dst, nil
}
func decodeRefreshService_SourceProgress(src *v1.SourceProgress) (*refresh.SourceProgress, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.SourceProgress)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func encodeRefreshService_SourceProgress(src *refresh.SourceProgress) (*v1.SourceProgress, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SourceProgress)
	{
		v := src.SourceId
		dst.SourceId = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func decodeRefreshService_TriggerRefreshRequest(src *v1.TriggerRefreshRequest) (*refresh.TriggerRefreshRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.TriggerRefreshRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FullRebuild
		dst.FullRebuild = v
	}
	{
		v := src.Background
		dst.Background = v
	}
	return dst, nil
}
func encodeRefreshService_TriggerRefreshRequest(src *refresh.TriggerRefreshRequest) (*v1.TriggerRefreshRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.TriggerRefreshRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.FullRebuild
		dst.FullRebuild = v
	}
	{
		v := src.Background
		dst.Background = v
	}
	return dst, nil
}
func decodeRefreshService_TriggerRefreshResponse(src *v1.TriggerRefreshResponse) (*refresh.TriggerRefreshResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(refresh.TriggerRefreshResponse)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func encodeRefreshService_TriggerRefreshResponse(src *refresh.TriggerRefreshResponse) (*v1.TriggerRefreshResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.TriggerRefreshResponse)
	{
		v := src.RunId
		dst.RunId = v
	}
	{
		v := src.State
		dst.State = v
	}
	return dst, nil
}
func (s *RefreshService) TriggerRefresh(ctx context.Context, req *v1.TriggerRefreshRequest) (*v1.TriggerRefreshResponse, error) {
	input, err := decodeRefreshService_TriggerRefreshRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.TriggerRefresh(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRefreshService_TriggerRefreshResponse(result)
}
func (s *RefreshService) ListRefreshRuns(ctx context.Context, req *v1.ListRefreshRunsRequest) (*v1.ListRefreshRunsResponse, error) {
	input, err := decodeRefreshService_ListRefreshRunsRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListRefreshRuns(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRefreshService_ListRefreshRunsResponse(result)
}
func (s *RefreshService) RetryFailedItems(ctx context.Context, req *v1.RetryFailedItemsRequest) (*v1.RetryFailedItemsResponse, error) {
	input, err := decodeRefreshService_RetryFailedItemsRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.RetryFailedItems(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeRefreshService_RetryFailedItemsResponse(result)
}
