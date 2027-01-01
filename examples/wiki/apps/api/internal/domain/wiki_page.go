package domain

import (
	"encoding/json"
	"time"

	wikipagev1 "example.com/wiki/api/wiki/v1"
	"github.com/google/uuid"
)

var (
	ErrWikiPageNotFound        = wikipagev1.DefaultErrorWikiPageNotFound()
	ErrWikiPageInvalidArgument = wikipagev1.DefaultErrorWikiPageInvalidArgument()
)

type WikiPageStatus int32

const (
	WikiPageStatusUnspecified WikiPageStatus = 0
	WikiPageStatusActive      WikiPageStatus = 1
	WikiPageStatusDeleted     WikiPageStatus = 2
)

// WikiPage is the WikiPage domain object (DO).
type WikiPage struct {
	ID             uuid.UUID
	SpaceId        string
	PageKey        string
	Title          string
	Summary        string
	MarkdownBody   string
	Version        int64
	SourceRefs     []string
	SchemaId       string
	Attributes     map[string]string
	Entries        json.RawMessage
	Archived       bool
	IdentityKey    string
	Quality        string
	Comparisons    map[string]string
	AttributeFacts json.RawMessage
	TopicId        string
	Status         WikiPageStatus
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
