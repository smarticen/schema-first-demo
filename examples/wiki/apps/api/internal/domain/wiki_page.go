package domain

import (
	"context"
	"encoding/json"
	"time"

	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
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
