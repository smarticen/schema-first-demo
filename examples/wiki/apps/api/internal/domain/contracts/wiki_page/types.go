package wiki_page

import (
	contracts "example.com/wiki/internal/domain/contracts"
)

type Timestamp = contracts.Timestamp
type Dimension = contracts.Dimension
type FactAlternative = contracts.FactAlternative
type FactDecision = contracts.FactDecision
type FactSelector = contracts.FactSelector
type Point = contracts.Point
type Applicability struct {
	Subject         string            "json:\"subject,omitempty\""
	Values          map[string]string "json:\"values,omitempty\""
	Comparisons     map[string]string "json:\"comparisons,omitempty\""
	Catalogs        map[string]string "json:\"catalogs,omitempty\""
	Unrestricted    []string          "json:\"unrestricted,omitempty\""
	Unknown         []string          "json:\"unknown,omitempty\""
	ContextEvidence []string          "json:\"context_evidence,omitempty\""
}
type AttributeFact struct {
	Key        string   "json:\"key,omitempty\""
	Value      string   "json:\"value,omitempty\""
	Evidence   []string "json:\"evidence,omitempty\""
	Comparison string   "json:\"comparison,omitempty\""
}
type BrowseDirectoryRequest struct {
	SpaceId       string            "json:\"space_id,omitempty\""
	NodeType      string            "json:\"node_type,omitempty\""
	Filters       map[string]string "json:\"filters,omitempty\""
	Cursor        string            "json:\"cursor,omitempty\""
	Limit         int32             "json:\"limit,omitempty\""
	Query         string            "json:\"query,omitempty\""
	LinkedTo      string            "json:\"linked_to,omitempty\""
	Archived      bool              "json:\"archived,omitempty\""
	IncludeRecent bool              "json:\"include_recent,omitempty\""
	PageKeys      []string          "json:\"page_keys,omitempty\""
	LinkedFrom    string            "json:\"linked_from,omitempty\""
	GroupLinks    bool              "json:\"group_links,omitempty\""
}
type BrowseDirectoryResponse struct {
	Groups           []*DirectoryGroup "json:\"groups,omitempty\""
	Items            []*PageListing    "json:\"items,omitempty\""
	NextCursor       string            "json:\"next_cursor,omitempty\""
	Total            int32             "json:\"total,omitempty\""
	FrequentEntities []*FrequentEntity "json:\"frequent_entities,omitempty\""
}
type CaseReview struct {
	Id          string            "json:\"id,omitempty\""
	Tag         string            "json:\"tag,omitempty\""
	Agent       string            "json:\"agent,omitempty\""
	Folder      string            "json:\"folder,omitempty\""
	Proposal    *WriteCaseRequest "json:\"proposal,omitempty\""
	Stale       bool              "json:\"stale,omitempty\""
	SubmittedAt int64             "json:\"submitted_at,omitempty\""
}
type Collaborator struct {
	Client string "json:\"client,omitempty\""
	Author string "json:\"author,omitempty\""
	Focus  string "json:\"focus,omitempty\""
}
type DirectoryGroup struct {
	SchemaId  string         "json:\"schema_id,omitempty\""
	Title     string         "json:\"title,omitempty\""
	Count     int32          "json:\"count,omitempty\""
	Recent    []*PageListing "json:\"recent,omitempty\""
	SchemaKey string         "json:\"schema_key,omitempty\""
}
type DocumentStatusRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	Id      string "json:\"id,omitempty\""
}
type DocumentStatusResponse struct {
	ServerPath         string "json:\"server_path,omitempty\""
	Room               string "json:\"room,omitempty\""
	Role               string "json:\"role,omitempty\""
	Persisted          []byte "json:\"persisted,omitempty\""
	Sequence           int64  "json:\"sequence,omitempty\""
	Version            string "json:\"version,omitempty\""
	Dirty              bool   "json:\"dirty,omitempty\""
	Title              string "json:\"title,omitempty\""
	SupportsBlockOrder bool   "json:\"supports_block_order,omitempty\""
	GrantId            string "json:\"grant_id,omitempty\""
}
type EvidenceGroup struct {
	Required []string "json:\"required,omitempty\""
	Excerpt  string   "json:\"excerpt,omitempty\""
}
type FrequentEntity struct {
	TopicId        string "json:\"topic_id,omitempty\""
	Title          string "json:\"title,omitempty\""
	ReferringPages int32  "json:\"referring_pages,omitempty\""
	PageKey        string "json:\"page_key,omitempty\""
}
type GetPageGraphRequest struct {
	Id string "json:\"id,omitempty\""
}
type GetPageGraphResponse struct {
	PageKey string      "json:\"page_key,omitempty\""
	Edges   []*PageEdge "json:\"edges,omitempty\""
}
type GraphNode struct {
	Id          string "json:\"id,omitempty\""
	PageKey     string "json:\"page_key,omitempty\""
	SchemaId    string "json:\"schema_id,omitempty\""
	Title       string "json:\"title,omitempty\""
	Highlighted bool   "json:\"highlighted,omitempty\""
}
type KnowledgeEntry struct {
	Id             string           "json:\"id,omitempty\""
	BlockKey       string           "json:\"block_key,omitempty\""
	Text           string           "json:\"text,omitempty\""
	Evidence       []string         "json:\"evidence,omitempty\""
	MediaRefs      []string         "json:\"media_refs,omitempty\""
	Scopes         []*Applicability "json:\"scopes,omitempty\""
	Quality        string           "json:\"quality,omitempty\""
	Rule           string           "json:\"rule,omitempty\""
	Title          string           "json:\"title,omitempty\""
	StepNo         int32            "json:\"step_no,omitempty\""
	Support        []*EvidenceGroup "json:\"support,omitempty\""
	SourceIdentity string           "json:\"source_identity,omitempty\""
	SectionTitle   string           "json:\"section_title,omitempty\""
	AssertionKey   string           "json:\"assertion_key,omitempty\""
	ReviewNote     string           "json:\"review_note,omitempty\""
	Facts          []*FactDecision  "json:\"facts,omitempty\""
}
type LibraryItem struct {
	Id       string "json:\"id,omitempty\""
	Parent   string "json:\"parent,omitempty\""
	Title    string "json:\"title,omitempty\""
	Kind     string "json:\"kind,omitempty\""
	Author   string "json:\"author,omitempty\""
	Updated  string "json:\"updated,omitempty\""
	Version  string "json:\"version,omitempty\""
	MimeType string "json:\"mime_type,omitempty\""
	IsMine   bool   "json:\"is_mine,omitempty\""
	Etag     string "json:\"etag,omitempty\""
}
type ListCaseReviewsRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	AfterId string "json:\"after_id,omitempty\""
}
type ListCaseReviewsResponse struct {
	Items  []*CaseReview "json:\"items,omitempty\""
	NextId string        "json:\"next_id,omitempty\""
}
type ListLibraryRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
}
type ListLibraryResponse struct {
	Items []*LibraryItem "json:\"items,omitempty\""
}
type PageEdge struct {
	FromPageKey string "json:\"from_page_key,omitempty\""
	ToPageKey   string "json:\"to_page_key,omitempty\""
	Relation    string "json:\"relation,omitempty\""
}
type PageListing struct {
	Id         string            "json:\"id,omitempty\""
	PageKey    string            "json:\"page_key,omitempty\""
	Title      string            "json:\"title,omitempty\""
	SchemaId   string            "json:\"schema_id,omitempty\""
	Attributes map[string]string "json:\"attributes,omitempty\""
	Quality    string            "json:\"quality,omitempty\""
	UpdatedAt  *Timestamp        "json:\"updated_at,omitempty\""
	Summary    string            "json:\"summary,omitempty\""
	Archived   bool              "json:\"archived,omitempty\""
	TopicId    string            "json:\"topic_id,omitempty\""
}
type ReadPublishedPageRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	PageKey string "json:\"page_key,omitempty\""
}
type ReviewCaseRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	Id      string "json:\"id,omitempty\""
	Tag     string "json:\"tag,omitempty\""
	Approve bool   "json:\"approve,omitempty\""
}
type ReviewCaseResponse struct {
}
type ReviewEntryRequest struct {
	SpaceId     string "json:\"space_id,omitempty\""
	PageKey     string "json:\"page_key,omitempty\""
	PageVersion int64  "json:\"page_version,omitempty\""
	EntryId     string "json:\"entry_id,omitempty\""
	Reason      string "json:\"reason,omitempty\""
	Decision    string "json:\"decision,omitempty\""
}
type ReviewEntryResponse struct {
	Quality string "json:\"quality,omitempty\""
}
type SaveCompleteDocumentRequest struct {
	SpaceId     string   "json:\"space_id,omitempty\""
	Id          string   "json:\"id,omitempty\""
	BaseVersion string   "json:\"base_version,omitempty\""
	Sequence    int64    "json:\"sequence,omitempty\""
	Snapshot    []byte   "json:\"snapshot,omitempty\""
	Title       string   "json:\"title,omitempty\""
	OrderedIds  []string "json:\"ordered_ids,omitempty\""
}
type SaveCompleteDocumentResponse struct {
	Version string "json:\"version,omitempty\""
}
type SaveLibraryItemRequest struct {
	SpaceId string       "json:\"space_id,omitempty\""
	Item    *LibraryItem "json:\"item,omitempty\""
	Remove  bool         "json:\"remove,omitempty\""
	Initial []byte       "json:\"initial,omitempty\""
}
type SaveLibraryItemResponse struct {
	Id string "json:\"id,omitempty\""
}
type SpaceGraphRequest struct {
	SpaceId     string   "json:\"space_id,omitempty\""
	CenterId    string   "json:\"center_id,omitempty\""
	Hops        int32    "json:\"hops,omitempty\""
	Limit       int32    "json:\"limit,omitempty\""
	Query       string   "json:\"query,omitempty\""
	HiddenTypes []string "json:\"hidden_types,omitempty\""
	Highlight   string   "json:\"highlight,omitempty\""
}
type SpaceGraphResponse struct {
	Edges       []*PageEdge  "json:\"edges,omitempty\""
	Nodes       []*GraphNode "json:\"nodes,omitempty\""
	Matching    int32        "json:\"matching,omitempty\""
	Highlighted int32        "json:\"highlighted,omitempty\""
}
type SyncDocumentRequest struct {
	SpaceId  string        "json:\"space_id,omitempty\""
	Id       string        "json:\"id,omitempty\""
	After    int64         "json:\"after,omitempty\""
	Mutation string        "json:\"mutation,omitempty\""
	Payload  []byte        "json:\"payload,omitempty\""
	Peer     *Collaborator "json:\"peer,omitempty\""
}
type SyncDocumentResponse struct {
	Cursor  int64           "json:\"cursor,omitempty\""
	Updates [][]byte        "json:\"updates,omitempty\""
	Peers   []*Collaborator "json:\"peers,omitempty\""
}
type UploadDocumentRequest struct {
	SpaceId     string "json:\"space_id,omitempty\""
	Parent      string "json:\"parent,omitempty\""
	Filename    string "json:\"filename,omitempty\""
	Content     []byte "json:\"content,omitempty\""
	ReplaceId   string "json:\"replace_id,omitempty\""
	BaseVersion string "json:\"base_version,omitempty\""
}
type UploadDocumentResponse struct {
	Id      string "json:\"id,omitempty\""
	Version string "json:\"version,omitempty\""
	Parts   int32  "json:\"parts,omitempty\""
}
type WikiPage struct {
	Id             string            "json:\"id,omitempty\""
	SpaceId        string            "json:\"space_id,omitempty\""
	PageKey        string            "json:\"page_key,omitempty\""
	Title          string            "json:\"title,omitempty\""
	Summary        string            "json:\"summary,omitempty\""
	MarkdownBody   string            "json:\"markdown_body,omitempty\""
	Version        int64             "json:\"version,omitempty\""
	SourceRefs     []string          "json:\"source_refs,omitempty\""
	Status         int32             "json:\"status,omitempty\""
	CreatedAt      *Timestamp        "json:\"created_at,omitempty\""
	UpdatedAt      *Timestamp        "json:\"updated_at,omitempty\""
	SchemaId       string            "json:\"schema_id,omitempty\""
	Attributes     map[string]string "json:\"attributes,omitempty\""
	Entries        []*KnowledgeEntry "json:\"entries,omitempty\""
	Archived       bool              "json:\"archived,omitempty\""
	IdentityKey    string            "json:\"identity_key,omitempty\""
	Quality        string            "json:\"quality,omitempty\""
	Comparisons    map[string]string "json:\"comparisons,omitempty\""
	AttributeFacts []*AttributeFact  "json:\"attribute_facts,omitempty\""
	TopicId        string            "json:\"topic_id,omitempty\""
}
type WriteCaseRequest struct {
	SpaceId     string   "json:\"space_id,omitempty\""
	FolderId    string   "json:\"folder_id,omitempty\""
	System      string   "json:\"system,omitempty\""
	CaseId      string   "json:\"case_id,omitempty\""
	EventId     string   "json:\"event_id,omitempty\""
	Action      string   "json:\"action,omitempty\""
	BaseVersion string   "json:\"base_version,omitempty\""
	Title       string   "json:\"title,omitempty\""
	Context     string   "json:\"context,omitempty\""
	Solution    string   "json:\"solution,omitempty\""
	Evidence    []string "json:\"evidence,omitempty\""
	Confirmed   bool     "json:\"confirmed,omitempty\""
}
type WriteCaseResponse struct {
	Id       string "json:\"id,omitempty\""
	Version  string "json:\"version,omitempty\""
	Replayed bool   "json:\"replayed,omitempty\""
	Conflict bool   "json:\"conflict,omitempty\""
	ReviewId string "json:\"review_id,omitempty\""
	Pending  bool   "json:\"pending,omitempty\""
	Declined bool   "json:\"declined,omitempty\""
}
