package domain

import (
	"context"
	"time"

	wikiv1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
	"github.com/google/uuid"
)

var (
	ErrReadingListInvalidArgument = wikiv1.DefaultErrorReadingListInvalidArgument()
	ErrReadingListNotFound        = wikiv1.DefaultErrorReadingListNotFound()
	ErrReadingListConflict        = wikiv1.DefaultErrorReadingListVersionConflict()
	ErrReadingListDuplicate       = wikiv1.DefaultErrorReadingListDuplicateTitle()
	ErrReadingListPageUnavailable = wikiv1.DefaultErrorReadingListPageUnavailable()
)

// Pages is a live projection. Only membership and read progress are personal.
type ReadingList struct {
	ID                   uuid.UUID
	SpaceID              string
	Title                string
	Version              int64
	CreatedAt, UpdatedAt time.Time
	Pages                []ReadingListPage
}

type ReadingListPage struct {
	PageID, PageKey, Title string
	Read                   bool
}

type ReadingPageAction uint8

const (
	AddReadingPage ReadingPageAction = iota + 1
	MarkReadingPageRead
	MarkReadingPageUnread
	RemoveReadingPage
)

type ReaderLists func(MemberScope) ReadingListStore

type ReadingListStore interface {
	ReadingListRepo
	ChangePage(context.Context, uuid.UUID, string, ReadingPageAction) error
}

// PersonalReadingLists is the application boundary. Only the session chooses the reader.
type PersonalReadingLists interface {
	CreateReadingList(context.Context, string, string, string) (*ReadingList, error)
	GetReadingList(context.Context, string, string) (*ReadingList, error)
	ListReadingLists(context.Context, string, ...aipquery.ListOption) ([]*ReadingList, error)
	UpdateReadingList(context.Context, string, string, int64, string) (*ReadingList, error)
	DeleteReadingList(context.Context, string, string, int64) error
	ChangeReadingListPage(context.Context, string, string, int64, string, ReadingPageAction) (*ReadingList, error)
}
