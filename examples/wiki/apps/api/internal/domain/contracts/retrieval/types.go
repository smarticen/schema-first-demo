package retrieval

import (
	contracts "example.com/wiki/internal/domain/contracts"
)

type Dimension = contracts.Dimension
type FactAlternative = contracts.FactAlternative
type FactDecision = contracts.FactDecision
type FactSelector = contracts.FactSelector
type Point = contracts.Point
type FileLocation struct {
	Anchor     string   "json:\"anchor,omitempty\""
	Locator    string   "json:\"locator,omitempty\""
	Preview    string   "json:\"preview,omitempty\""
	MediaIds   []string "json:\"media_ids,omitempty\""
	PreviewUrl string   "json:\"preview_url,omitempty\""
}
type GetRawAssetRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	AssetId string "json:\"asset_id,omitempty\""
	Version string "json:\"version,omitempty\""
}
type GetRawAssetResponse struct {
	AssetId    string "json:\"asset_id,omitempty\""
	MimeType   string "json:\"mime_type,omitempty\""
	SignedUrl  string "json:\"signed_url,omitempty\""
	Version    string "json:\"version,omitempty\""
	PosterUrl  string "json:\"poster_url,omitempty\""
	IsAnimated bool   "json:\"is_animated,omitempty\""
	Anchor     string "json:\"anchor,omitempty\""
	Caption    string "json:\"caption,omitempty\""
}
type GetRawFileRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	FileId  string "json:\"file_id,omitempty\""
	Version string "json:\"version,omitempty\""
}
type GetRawFileResponse struct {
	FileId        string          "json:\"file_id,omitempty\""
	Filename      string          "json:\"filename,omitempty\""
	MimeType      string          "json:\"mime_type,omitempty\""
	DownloadUrl   string          "json:\"download_url,omitempty\""
	OriginUrl     string          "json:\"origin_url,omitempty\""
	LatestVersion string          "json:\"latest_version,omitempty\""
	Title         string          "json:\"title,omitempty\""
	CitedBy       []string        "json:\"cited_by,omitempty\""
	Version       string          "json:\"version,omitempty\""
	Locations     []*FileLocation "json:\"locations,omitempty\""
	Sha256        string          "json:\"sha256,omitempty\""
	Size          int64           "json:\"size,omitempty\""
}
type ReadRawSourceRequest struct {
	SpaceId  string "json:\"space_id,omitempty\""
	SourceId string "json:\"source_id,omitempty\""
	Version  string "json:\"version,omitempty\""
	Anchor   string "json:\"anchor,omitempty\""
}
type ReadRawSourceResponse struct {
	SourceId      string   "json:\"source_id,omitempty\""
	Version       string   "json:\"version,omitempty\""
	Anchor        string   "json:\"anchor,omitempty\""
	Content       string   "json:\"content,omitempty\""
	OriginUrl     string   "json:\"origin_url,omitempty\""
	LatestVersion string   "json:\"latest_version,omitempty\""
	Title         string   "json:\"title,omitempty\""
	CitedBy       []string "json:\"cited_by,omitempty\""
	Locator       string   "json:\"locator,omitempty\""
	MediaIds      []string "json:\"media_ids,omitempty\""
}
type ResolvedSource struct {
	SourceId   string   "json:\"source_id,omitempty\""
	Version    string   "json:\"version,omitempty\""
	Title      string   "json:\"title,omitempty\""
	OriginUrl  string   "json:\"origin_url,omitempty\""
	Anchors    []string "json:\"anchors,omitempty\""
	SourceType string   "json:\"source_type,omitempty\""
}
type SearchEvidenceGroup struct {
	Required []string "json:\"required,omitempty\""
}
type SearchHit struct {
	PageKey       string                 "json:\"page_key,omitempty\""
	Title         string                 "json:\"title,omitempty\""
	Snippet       string                 "json:\"snippet,omitempty\""
	Anchor        string                 "json:\"anchor,omitempty\""
	Score         float64                "json:\"score,omitempty\""
	SourceId      string                 "json:\"source_id,omitempty\""
	Version       string                 "json:\"version,omitempty\""
	EntryId       string                 "json:\"entry_id,omitempty\""
	CitationIds   []string               "json:\"citation_ids,omitempty\""
	AssetIds      []string               "json:\"asset_ids,omitempty\""
	Quality       string                 "json:\"quality,omitempty\""
	Fresh         bool                   "json:\"fresh,omitempty\""
	PageId        string                 "json:\"page_id,omitempty\""
	LinkedPages   []string               "json:\"linked_pages,omitempty\""
	StepNo        int32                  "json:\"step_no,omitempty\""
	BlockKey      string                 "json:\"block_key,omitempty\""
	Subject       string                 "json:\"subject,omitempty\""
	Conditions    map[string]string      "json:\"conditions,omitempty\""
	Coverage      string                 "json:\"coverage,omitempty\""
	Authoritative bool                   "json:\"authoritative,omitempty\""
	Support       []*SearchEvidenceGroup "json:\"support,omitempty\""
	Locator       string                 "json:\"locator,omitempty\""
}
type SearchKnowledgeRequest struct {
	SpaceId        string            "json:\"space_id,omitempty\""
	Query          string            "json:\"query,omitempty\""
	ImageAssetId   string            "json:\"image_asset_id,omitempty\""
	TopK           int32             "json:\"top_k,omitempty\""
	ImageData      string            "json:\"image_data,omitempty\""
	NodeType       string            "json:\"node_type,omitempty\""
	SourceType     string            "json:\"source_type,omitempty\""
	SourceId       string            "json:\"source_id,omitempty\""
	Filters        map[string]string "json:\"filters,omitempty\""
	Subject        string            "json:\"subject,omitempty\""
	Conditions     map[string]string "json:\"conditions,omitempty\""
	Fact           *FactSelector     "json:\"fact,omitempty\""
	EvidenceBudget int32             "json:\"evidence_budget,omitempty\""
}
type SearchKnowledgeResponse struct {
	Hits            []*SearchHit                    "json:\"hits,omitempty\""
	WikiHits        []*SearchHit                    "json:\"wiki_hits,omitempty\""
	RawHits         []*SearchHit                    "json:\"raw_hits,omitempty\""
	ResolvedSources map[string]*ResolvedSource      "json:\"resolved_sources,omitempty\""
	ResolvedAssets  map[string]*GetRawAssetResponse "json:\"resolved_assets,omitempty\""
	RetrievalMode   string                          "json:\"retrieval_mode,omitempty\""
	Decision        *FactDecision                   "json:\"decision,omitempty\""
}
type ShareMediaRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	AssetId string "json:\"asset_id,omitempty\""
	Version string "json:\"version,omitempty\""
	Enabled bool   "json:\"enabled,omitempty\""
}
type ShareMediaResponse struct {
	Url string "json:\"url,omitempty\""
}
