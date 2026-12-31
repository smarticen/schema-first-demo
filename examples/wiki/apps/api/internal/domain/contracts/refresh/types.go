package refresh

import (
	contracts "example.com/wiki/internal/domain/contracts"
)

type Timestamp = contracts.Timestamp
type ListRefreshRunsRequest struct {
	SpaceId  string "json:\"space_id,omitempty\""
	PageSize int32  "json:\"page_size,omitempty\""
}
type ListRefreshRunsResponse struct {
	Runs []*RefreshRun "json:\"runs,omitempty\""
}
type RefreshRun struct {
	Id               string            "json:\"id,omitempty\""
	SpaceId          string            "json:\"space_id,omitempty\""
	Phase            string            "json:\"phase,omitempty\""
	State            string            "json:\"state,omitempty\""
	ChangedCount     int32             "json:\"changed_count,omitempty\""
	FailedCount      int32             "json:\"failed_count,omitempty\""
	ErrorSummary     string            "json:\"error_summary,omitempty\""
	StartedAt        *Timestamp        "json:\"started_at,omitempty\""
	FinishedAt       *Timestamp        "json:\"finished_at,omitempty\""
	WithdrawnCount   int32             "json:\"withdrawn_count,omitempty\""
	PublicationCount int32             "json:\"publication_count,omitempty\""
	Unchanged        bool              "json:\"unchanged,omitempty\""
	Sources          []*SourceProgress "json:\"sources,omitempty\""
}
type RetryFailedItemsRequest struct {
	RunId      string "json:\"run_id,omitempty\""
	Background bool   "json:\"background,omitempty\""
}
type RetryFailedItemsResponse struct {
	RunId       string "json:\"run_id,omitempty\""
	QueuedCount int32  "json:\"queued_count,omitempty\""
}
type SourceProgress struct {
	SourceId string "json:\"source_id,omitempty\""
	State    string "json:\"state,omitempty\""
}
type TriggerRefreshRequest struct {
	SpaceId     string "json:\"space_id,omitempty\""
	FullRebuild bool   "json:\"full_rebuild,omitempty\""
	Background  bool   "json:\"background,omitempty\""
}
type TriggerRefreshResponse struct {
	RunId string "json:\"run_id,omitempty\""
	State string "json:\"state,omitempty\""
}
