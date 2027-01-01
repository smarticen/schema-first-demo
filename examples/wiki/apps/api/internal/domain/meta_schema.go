package domain

import (
	"encoding/json"
	"time"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	"github.com/google/uuid"
)

var (
	ErrMetaSchemaNotFound        = metaschemav1.DefaultErrorMetaSchemaNotFound()
	ErrMetaSchemaInvalidArgument = metaschemav1.DefaultErrorMetaSchemaInvalidArgument()
)

type MetaSchemaStatus int32

const (
	MetaSchemaStatusUnspecified MetaSchemaStatus = 0
	MetaSchemaStatusActive      MetaSchemaStatus = 1
	MetaSchemaStatusDeleted     MetaSchemaStatus = 2
)

// MetaSchema is the MetaSchema domain object (DO).
type MetaSchema struct {
	ID             uuid.UUID
	SpaceId        string
	SchemaKey      string
	Title          string
	Version        int64
	Properties     json.RawMessage
	Blocks         json.RawMessage
	Kind           string
	InstancePolicy string
	InstanceList   string
	Hint           string
	Backfill       bool
	Questions      json.RawMessage
	OrderedSets    json.RawMessage
	CoverageReview string
	Status         MetaSchemaStatus
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
