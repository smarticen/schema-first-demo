package domain

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

type ReadingListActions interface {
	Transaction
	CreateReadingList(context.Context, *ReadingList) (*ReadingList, error)
	GetReadingList(context.Context, uuid.UUID) (*ReadingList, error)
	ListReadingLists(context.Context, ...aipquery.ListOption) ([]*ReadingList, error)
	UpdateReadingList(context.Context, *ReadingList) (*ReadingList, error)
	DeleteReadingList(context.Context, uuid.UUID) error
}

// ReadingListRepo is the persistence interface for ReadingList.
type ReadingListRepo interface {
	Transaction
	FindByID(context.Context, uuid.UUID) (*ReadingList, error)
	ListReadingLists(context.Context, ...aipquery.ListOption) ([]*ReadingList, error)
	CreateReadingList(context.Context, *ReadingList) (*ReadingList, error)
	UpdateReadingList(context.Context, *ReadingList) (*ReadingList, error)
	DeleteReadingList(context.Context, uuid.UUID) error
}

// ReadingListUsecase coordinates ReadingList business logic.
type ReadingListUsecase struct {
	repo ReadingListRepo
}

func NewReadingListUsecase(repo ReadingListRepo) *ReadingListUsecase {
	return &ReadingListUsecase{repo: repo}
}

func (uc *ReadingListUsecase) GetReadingList(ctx context.Context, id uuid.UUID) (*ReadingList, error) {
	if id == uuid.Nil {
		return nil, ErrReadingListInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *ReadingListUsecase) ListReadingLists(ctx context.Context, opts ...aipquery.ListOption) ([]*ReadingList, error) {
	return uc.repo.ListReadingLists(ctx, opts...)
}

func (uc *ReadingListUsecase) CreateReadingList(ctx context.Context, item *ReadingList) (*ReadingList, error) {
	if item == nil {
		return nil, ErrReadingListInvalidArgument
	}
	return uc.repo.CreateReadingList(ctx, item)
}

// InTx runs fn in the repository transaction shared by hooks and CRUD calls.
func (uc *ReadingListUsecase) InTx(ctx context.Context, fn func(context.Context) error) error {
	return uc.repo.InTx(ctx, fn)
}

func (uc *ReadingListUsecase) UpdateReadingList(ctx context.Context, item *ReadingList) (*ReadingList, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrReadingListInvalidArgument
	}
	return uc.repo.UpdateReadingList(ctx, item)
}

func (uc *ReadingListUsecase) DeleteReadingList(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrReadingListInvalidArgument
	}
	return uc.repo.DeleteReadingList(ctx, id)
}
