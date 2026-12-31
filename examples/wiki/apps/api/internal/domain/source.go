package domain

import (
	"context"
	"time"

	sourcev1 "example.com/wiki/api/source/v1"
	"example.com/wiki/internal/aipquery"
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

// SourceRepo is the persistence interface for Source.
type SourceRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*Source, error)
	ListSources(context.Context, ...aipquery.ListOption) ([]*Source, error)
	CreateSource(context.Context, *Source) (*Source, error)
	UpdateSource(context.Context, *Source) (*Source, error)
	DeleteSource(context.Context, uuid.UUID) error
}

// SourceUsecase coordinates Source business logic.
type SourceUsecase struct {
	repo SourceRepo
}

func NewSourceUsecase(repo SourceRepo) *SourceUsecase {
	return &SourceUsecase{repo: repo}
}

func (uc *SourceUsecase) GetSource(ctx context.Context, id uuid.UUID) (*Source, error) {
	if id == uuid.Nil {
		return nil, ErrSourceInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *SourceUsecase) ListSources(ctx context.Context, opts ...aipquery.ListOption) ([]*Source, error) {
	return uc.repo.ListSources(ctx, opts...)
}

func (uc *SourceUsecase) CreateSource(ctx context.Context, item *Source) (*Source, error) {
	if item == nil {
		return nil, ErrSourceInvalidArgument
	}
	return uc.repo.CreateSource(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *SourceUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *SourceUsecase) UpdateSource(ctx context.Context, item *Source) (*Source, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrSourceInvalidArgument
	}
	return uc.repo.UpdateSource(ctx, item)
}

func (uc *SourceUsecase) DeleteSource(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrSourceInvalidArgument
	}
	return uc.repo.DeleteSource(ctx, id)
}
