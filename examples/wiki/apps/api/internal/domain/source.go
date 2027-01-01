package domain

import (
	"time"

	sourcev1 "example.com/wiki/api/source/v1"
	"github.com/google/uuid"
)

var (
	ErrSourceNotFound        = sourcev1.DefaultErrorSourceNotFound()
	ErrSourceInvalidArgument = sourcev1.DefaultErrorSourceInvalidArgument()
)

type SourceStatus int32

const (
	SourceStatusUnspecified SourceStatus = 0
	SourceStatusActive      SourceStatus = 1
	SourceStatusDeleted     SourceStatus = 2
)

// Source is the Source domain object (DO).
type Source struct {
	ID         uuid.UUID
	SpaceId    string
	Name       string
	SourceType string
	Tags       []string
	Config     map[string]string
	SyncCursor string
	Status     SourceStatus
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
