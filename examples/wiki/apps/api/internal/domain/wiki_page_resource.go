package domain

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

type WikiPageActions interface {
	Transaction
	CreateWikiPage(context.Context, *WikiPage) (*WikiPage, error)
	GetWikiPage(context.Context, uuid.UUID) (*WikiPage, error)
	ListWikiPages(context.Context, ...aipquery.ListOption) ([]*WikiPage, error)
	UpdateWikiPage(context.Context, *WikiPage) (*WikiPage, error)
	DeleteWikiPage(context.Context, uuid.UUID) error
}

// WikiPageRepo is the persistence interface for WikiPage.
type WikiPageRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*WikiPage, error)
	ListWikiPages(context.Context, ...aipquery.ListOption) ([]*WikiPage, error)
	CreateWikiPage(context.Context, *WikiPage) (*WikiPage, error)
	UpdateWikiPage(context.Context, *WikiPage) (*WikiPage, error)
	DeleteWikiPage(context.Context, uuid.UUID) error
}

// WikiPageUsecase coordinates WikiPage business logic.
type WikiPageUsecase struct {
	repo WikiPageRepo
}

func NewWikiPageUsecase(repo WikiPageRepo) *WikiPageUsecase {
	return &WikiPageUsecase{repo: repo}
}

func (uc *WikiPageUsecase) GetWikiPage(ctx context.Context, id uuid.UUID) (*WikiPage, error) {
	if id == uuid.Nil {
		return nil, ErrWikiPageInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *WikiPageUsecase) ListWikiPages(ctx context.Context, opts ...aipquery.ListOption) ([]*WikiPage, error) {
	return uc.repo.ListWikiPages(ctx, opts...)
}

func (uc *WikiPageUsecase) CreateWikiPage(ctx context.Context, item *WikiPage) (*WikiPage, error) {
	if item == nil {
		return nil, ErrWikiPageInvalidArgument
	}
	return uc.repo.CreateWikiPage(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *WikiPageUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *WikiPageUsecase) UpdateWikiPage(ctx context.Context, item *WikiPage) (*WikiPage, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrWikiPageInvalidArgument
	}
	return uc.repo.UpdateWikiPage(ctx, item)
}

func (uc *WikiPageUsecase) DeleteWikiPage(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrWikiPageInvalidArgument
	}
	return uc.repo.DeleteWikiPage(ctx, id)
}
