package domain

import (
	"context"
	"encoding/json"
	"time"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	"example.com/wiki/internal/aipquery"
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

// MetaSchemaRepo is the persistence interface for MetaSchema.
type MetaSchemaRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*MetaSchema, error)
	ListMetaSchemas(context.Context, ...aipquery.ListOption) ([]*MetaSchema, error)
	CreateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	UpdateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	DeleteMetaSchema(context.Context, uuid.UUID) error
}

// MetaSchemaUsecase coordinates MetaSchema business logic.
type MetaSchemaUsecase struct {
	repo MetaSchemaRepo
}

func NewMetaSchemaUsecase(repo MetaSchemaRepo) *MetaSchemaUsecase {
	return &MetaSchemaUsecase{repo: repo}
}

func (uc *MetaSchemaUsecase) GetMetaSchema(ctx context.Context, id uuid.UUID) (*MetaSchema, error) {
	if id == uuid.Nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *MetaSchemaUsecase) ListMetaSchemas(ctx context.Context, opts ...aipquery.ListOption) ([]*MetaSchema, error) {
	return uc.repo.ListMetaSchemas(ctx, opts...)
}

func (uc *MetaSchemaUsecase) CreateMetaSchema(ctx context.Context, item *MetaSchema) (*MetaSchema, error) {
	if item == nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	return uc.repo.CreateMetaSchema(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *MetaSchemaUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *MetaSchemaUsecase) UpdateMetaSchema(ctx context.Context, item *MetaSchema) (*MetaSchema, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	return uc.repo.UpdateMetaSchema(ctx, item)
}

func (uc *MetaSchemaUsecase) DeleteMetaSchema(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrMetaSchemaInvalidArgument
	}
	return uc.repo.DeleteMetaSchema(ctx, id)
}
