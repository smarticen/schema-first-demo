package domain

import (
	"context"
	"time"

	spacev1 "example.com/wiki/api/space/v1"
	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

var (
	ErrSpaceNotFound        = spacev1.DefaultErrorSpaceNotFound()
	ErrSpaceInvalidArgument = spacev1.DefaultErrorSpaceInvalidArgument()
)

type SpaceStatus int32

const (
	SpaceStatusUnspecified SpaceStatus = 0
	SpaceStatusActive      SpaceStatus = 1
	SpaceStatusDeleted     SpaceStatus = 2
)

// Space is the Space domain object (DO).
type Space struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Description     string
	RefreshSchedule string
	Version         int64
	Status          SpaceStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SpaceRepo is the persistence interface for Space.
type SpaceRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*Space, error)
	ListSpaces(context.Context, ...aipquery.ListOption) ([]*Space, error)
	CreateSpace(context.Context, *Space) (*Space, error)
	UpdateSpace(context.Context, *Space) (*Space, error)
	DeleteSpace(context.Context, uuid.UUID) error
}

// SpaceUsecase coordinates Space business logic.
type SpaceUsecase struct {
	repo SpaceRepo
}

func NewSpaceUsecase(repo SpaceRepo) *SpaceUsecase {
	return &SpaceUsecase{repo: repo}
}

func (uc *SpaceUsecase) GetSpace(ctx context.Context, id uuid.UUID) (*Space, error) {
	if id == uuid.Nil {
		return nil, ErrSpaceInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *SpaceUsecase) ListSpaces(ctx context.Context, opts ...aipquery.ListOption) ([]*Space, error) {
	return uc.repo.ListSpaces(ctx, opts...)
}

func (uc *SpaceUsecase) CreateSpace(ctx context.Context, item *Space) (*Space, error) {
	if item == nil {
		return nil, ErrSpaceInvalidArgument
	}
	return uc.repo.CreateSpace(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *SpaceUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *SpaceUsecase) UpdateSpace(ctx context.Context, item *Space) (*Space, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrSpaceInvalidArgument
	}
	return uc.repo.UpdateSpace(ctx, item)
}

func (uc *SpaceUsecase) DeleteSpace(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrSpaceInvalidArgument
	}
	return uc.repo.DeleteSpace(ctx, id)
}
