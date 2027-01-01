package domain

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

type SpaceActions interface {
	Transaction
	CreateSpace(context.Context, *Space) (*Space, error)
	GetSpace(context.Context, uuid.UUID) (*Space, error)
	ListSpaces(context.Context, ...aipquery.ListOption) ([]*Space, error)
	UpdateSpace(context.Context, *Space) (*Space, error)
	DeleteSpace(context.Context, uuid.UUID) error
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
