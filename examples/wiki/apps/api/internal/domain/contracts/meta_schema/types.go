package meta_schema

import (
	contracts "example.com/wiki/internal/domain/contracts"
)

type Timestamp = contracts.Timestamp
type ComputeSchemaDiffRequest struct {
	Id                 string             "json:\"id,omitempty\""
	ProposedProperties []*PropertyDef     "json:\"proposed_properties,omitempty\""
	ProposedBlocks     []*ContentBlockDef "json:\"proposed_blocks,omitempty\""
}
type ComputeSchemaDiffResponse struct {
	Breaking         bool     "json:\"breaking,omitempty\""
	ImpactedPageKeys []string "json:\"impacted_page_keys,omitempty\""
	Warnings         []string "json:\"warnings,omitempty\""
}
type ContentBlockDef struct {
	Key          string "json:\"key,omitempty\""
	Title        string "json:\"title,omitempty\""
	Instructions string "json:\"instructions,omitempty\""
	Rule         string "json:\"rule,omitempty\""
	Required     bool   "json:\"required,omitempty\""
}
type Dimension = contracts.Dimension
type GovernanceIssue struct {
	Kind     string   "json:\"kind,omitempty\""
	PageKey  string   "json:\"page_key,omitempty\""
	SourceId string   "json:\"source_id,omitempty\""
	Detail   string   "json:\"detail,omitempty\""
	Evidence []string "json:\"evidence,omitempty\""
	SchemaId string   "json:\"schema_id,omitempty\""
}
type InspectGovernanceRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
}
type InspectGovernanceResponse struct {
	Published     []*MetaSchema      "json:\"published,omitempty\""
	Pending       []*SchemaChange    "json:\"pending,omitempty\""
	Issues        []*GovernanceIssue "json:\"issues,omitempty\""
	RecentChanges []*PageChange      "json:\"recent_changes,omitempty\""
}
type MetaSchema struct {
	Id             string             "json:\"id,omitempty\""
	SpaceId        string             "json:\"space_id,omitempty\""
	SchemaKey      string             "json:\"schema_key,omitempty\""
	Title          string             "json:\"title,omitempty\""
	Version        int64              "json:\"version,omitempty\""
	Properties     []*PropertyDef     "json:\"properties,omitempty\""
	Blocks         []*ContentBlockDef "json:\"blocks,omitempty\""
	Status         int32              "json:\"status,omitempty\""
	CreatedAt      *Timestamp         "json:\"created_at,omitempty\""
	UpdatedAt      *Timestamp         "json:\"updated_at,omitempty\""
	Kind           string             "json:\"kind,omitempty\""
	InstancePolicy string             "json:\"instance_policy,omitempty\""
	InstanceList   string             "json:\"instance_list,omitempty\""
	Hint           string             "json:\"hint,omitempty\""
	Backfill       bool               "json:\"backfill,omitempty\""
	Questions      []*QuestionDef     "json:\"questions,omitempty\""
	OrderedSets    []*OrderedSet      "json:\"ordered_sets,omitempty\""
	CoverageReview string             "json:\"coverage_review,omitempty\""
}
type OrderedBranch struct {
	Id       string           "json:\"id,omitempty\""
	Label    string           "json:\"label,omitempty\""
	Revision int32            "json:\"revision,omitempty\""
	Members  []*OrderedMember "json:\"members,omitempty\""
}
type OrderedMember struct {
	Id    string "json:\"id,omitempty\""
	Label string "json:\"label,omitempty\""
}
type OrderedRange struct {
	OwnerId  string      "json:\"owner_id,omitempty\""
	SetId    string      "json:\"set_id,omitempty\""
	BranchId string      "json:\"branch_id,omitempty\""
	Revision int32       "json:\"revision,omitempty\""
	Lower    *RangeBound "json:\"lower,omitempty\""
	Upper    *RangeBound "json:\"upper,omitempty\""
}
type OrderedSet struct {
	Id       string           "json:\"id,omitempty\""
	Label    string           "json:\"label,omitempty\""
	OwnerId  string           "json:\"owner_id,omitempty\""
	Branches []*OrderedBranch "json:\"branches,omitempty\""
}
type PageChange struct {
	PageKey   string "json:\"page_key,omitempty\""
	EntryId   string "json:\"entry_id,omitempty\""
	Operation string "json:\"operation,omitempty\""
	Reason    string "json:\"reason,omitempty\""
	RunId     string "json:\"run_id,omitempty\""
}
type Point = contracts.Point
type PreviewEvolutionRequest struct {
	SpaceId          string       "json:\"space_id,omitempty\""
	Proposed         *MetaSchema  "json:\"proposed,omitempty\""
	Retirement       string       "json:\"retirement,omitempty\""
	TargetId         string       "json:\"target_id,omitempty\""
	SamplePoint      *Point       "json:\"sample_point,omitempty\""
	SampleDimensions []*Dimension "json:\"sample_dimensions,omitempty\""
	SampleQuestionId string       "json:\"sample_question_id,omitempty\""
	SampleOwnerId    string       "json:\"sample_owner_id,omitempty\""
}
type PropertyDef struct {
	Key             string          "json:\"key,omitempty\""
	Label           string          "json:\"label,omitempty\""
	ValueType       string          "json:\"value_type,omitempty\""
	Required        bool            "json:\"required,omitempty\""
	TargetType      string          "json:\"target_type,omitempty\""
	Multiple        bool            "json:\"multiple,omitempty\""
	ValuePolicy     string          "json:\"value_policy,omitempty\""
	Options         string          "json:\"options,omitempty\""
	RefRelationProp string          "json:\"ref_relation_prop,omitempty\""
	Applicability   bool            "json:\"applicability,omitempty\""
	Comparison      string          "json:\"comparison,omitempty\""
	OrderedSetId    string          "json:\"ordered_set_id,omitempty\""
	Ranges          []*OrderedRange "json:\"ranges,omitempty\""
	OwnerRelation   string          "json:\"owner_relation,omitempty\""
}
type QuestionDef struct {
	Id            string   "json:\"id,omitempty\""
	Label         string   "json:\"label,omitempty\""
	OwnerRelation string   "json:\"owner_relation,omitempty\""
	PrimaryKind   string   "json:\"primary_kind,omitempty\""
	PrimaryField  string   "json:\"primary_field,omitempty\""
	OrderedSetId  string   "json:\"ordered_set_id,omitempty\""
	AxisIds       []string "json:\"axis_ids,omitempty\""
	Meaning       string   "json:\"meaning,omitempty\""
}
type RangeBound struct {
	Mode     string "json:\"mode,omitempty\""
	MemberId string "json:\"member_id,omitempty\""
	OwnerId  string "json:\"owner_id,omitempty\""
	SetId    string "json:\"set_id,omitempty\""
	BranchId string "json:\"branch_id,omitempty\""
	Revision int32  "json:\"revision,omitempty\""
}
type RetireSchemaRequest struct {
	SpaceId     string "json:\"space_id,omitempty\""
	Id          string "json:\"id,omitempty\""
	Version     int64  "json:\"version,omitempty\""
	Strategy    string "json:\"strategy,omitempty\""
	TargetId    string "json:\"target_id,omitempty\""
	MergeReview string "json:\"merge_review,omitempty\""
}
type SchemaChange struct {
	SchemaId          string   "json:\"schema_id,omitempty\""
	Title             string   "json:\"title,omitempty\""
	Strategy          string   "json:\"strategy,omitempty\""
	Warnings          []string "json:\"warnings,omitempty\""
	BlockedBy         []string "json:\"blocked_by,omitempty\""
	ImpactedPageKeys  []string "json:\"impacted_page_keys,omitempty\""
	TargetId          string   "json:\"target_id,omitempty\""
	PageCount         int32    "json:\"page_count,omitempty\""
	TargetVersion     int64    "json:\"target_version,omitempty\""
	AffectedTypes     []string "json:\"affected_types,omitempty\""
	IndirectPageCount int32    "json:\"indirect_page_count,omitempty\""
	CoverageToken     string   "json:\"coverage_token,omitempty\""
	ReviewRequired    bool     "json:\"review_required,omitempty\""
	CoveredPoints     []*Point "json:\"covered_points,omitempty\""
	ReviewPageKeys    []string "json:\"review_page_keys,omitempty\""
	ExitingPageKeys   []string "json:\"exiting_page_keys,omitempty\""
}
