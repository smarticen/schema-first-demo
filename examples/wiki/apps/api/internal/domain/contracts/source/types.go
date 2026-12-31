package source

type Classification struct {
	SchemaId      string            "json:\"schema_id,omitempty\""
	Topic         string            "json:\"topic,omitempty\""
	EventId       string            "json:\"event_id,omitempty\""
	Values        map[string]string "json:\"values,omitempty\""
	Comparisons   map[string]string "json:\"comparisons,omitempty\""
	Conditions    []*ContextRow     "json:\"conditions,omitempty\""
	Anchors       []string          "json:\"anchors,omitempty\""
	Key           string            "json:\"key,omitempty\""
	AssertionKeys map[string]string "json:\"assertion_keys,omitempty\""
}
type ClassifyDocumentRequest struct {
	SpaceId     string            "json:\"space_id,omitempty\""
	SourceId    string            "json:\"source_id,omitempty\""
	BaseVersion string            "json:\"base_version,omitempty\""
	Targets     []*Classification "json:\"targets,omitempty\""
}
type ClassifyDocumentResponse struct {
	Version string "json:\"version,omitempty\""
}
type ConnectorItem struct {
	ExternalId string "json:\"external_id,omitempty\""
	SourceId   string "json:\"source_id,omitempty\""
	Version    string "json:\"version,omitempty\""
	Container  string "json:\"container,omitempty\""
	Kind       string "json:\"kind,omitempty\""
	State      string "json:\"state,omitempty\""
}
type ConnectorProblem struct {
	ExternalId string "json:\"external_id,omitempty\""
	Reason     string "json:\"reason,omitempty\""
	Updated    string "json:\"updated,omitempty\""
}
type ContextRow struct {
	Anchor       string            "json:\"anchor,omitempty\""
	Subject      string            "json:\"subject,omitempty\""
	Values       map[string]string "json:\"values,omitempty\""
	Unrestricted []string          "json:\"unrestricted,omitempty\""
	Unknown      []string          "json:\"unknown,omitempty\""
}
type DescribeConnectorRequest struct {
	SpaceId  string "json:\"space_id,omitempty\""
	SourceId string "json:\"source_id,omitempty\""
}
type DescribeConnectorResponse struct {
	Items  []*ConnectorItem    "json:\"items,omitempty\""
	Issues []*ConnectorProblem "json:\"issues,omitempty\""
}
type PreviewWithdrawalRequest struct {
	SpaceId  string "json:\"space_id,omitempty\""
	SourceId string "json:\"source_id,omitempty\""
}
type PreviewWithdrawalResponse struct {
	Documents      int32    "json:\"documents,omitempty\""
	Pages          int32    "json:\"pages,omitempty\""
	Media          int32    "json:\"media,omitempty\""
	Entries        int32    "json:\"entries,omitempty\""
	AffectedTitles []string "json:\"affected_titles,omitempty\""
}
type SyncSourceRequest struct {
	Id       string "json:\"id,omitempty\""
	FullSync bool   "json:\"full_sync,omitempty\""
}
type SyncSourceResponse struct {
	SyncCursor  string "json:\"sync_cursor,omitempty\""
	SyncedCount int32  "json:\"synced_count,omitempty\""
}
