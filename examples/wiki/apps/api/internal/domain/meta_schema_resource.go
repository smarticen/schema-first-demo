package domain

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

type MetaSchemaActions interface {
	Transaction
	CreateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	GetMetaSchema(context.Context, uuid.UUID) (*MetaSchema, error)
	ListMetaSchemas(context.Context, ...aipquery.ListOption) ([]*MetaSchema, error)
	UpdateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	DeleteMetaSchema(context.Context, uuid.UUID) error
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
