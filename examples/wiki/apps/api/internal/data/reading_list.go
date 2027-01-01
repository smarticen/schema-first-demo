package data

import (
	"context"
	"time"

	"example.com/wiki/internal/domain"
	db "example.com/wiki/internal/queries"
	"github.com/google/uuid"
)

type readingListRepo struct {
	scopedReadingListRepo
}

func NewReaderLists(data *Data) domain.ReaderLists {
	return func(scope domain.MemberScope) domain.ReadingListStore {
		return &readingListRepo{scopedReadingListRepo{data: data, scope: scope}}
	}
}

// Only details include the live projection. Listing the names never reads pages.
func (r *readingListRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.ReadingList, error) {
	list, err := r.scopedReadingListRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	pages, err := r.data.Q(ctx).ReadingListPages(ctx, db.ReadingListPagesParams{
		ListID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail,
	})
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		list.Pages = append(list.Pages, domain.ReadingListPage{PageID: page.ID, PageKey: page.PageKey, Title: page.Title, Read: page.IsRead != 0})
	}
	return list, nil
}

func (r *readingListRepo) ChangePage(ctx context.Context, id uuid.UUID, pageID string, action domain.ReadingPageAction) error {
	q := r.data.Q(ctx)
	var n int64
	var err error
	switch action {
	case domain.AddReadingPage:
		n, err = q.AddReadingListPage(ctx, db.AddReadingListPageParams{
			ListID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail,
			PageID: pageID, AddedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z"),
		})
	case domain.RemoveReadingPage:
		n, err = q.RemoveReadingListPage(ctx, db.RemoveReadingListPageParams{
			ListID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail, PageID: pageID,
		})
	case domain.MarkReadingPageRead, domain.MarkReadingPageUnread:
		params := db.SetReadingListPageReadParams{
			ListID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail, PageID: pageID,
		}
		if action == domain.MarkReadingPageRead {
			params.IsRead = 1
		}
		n, err = q.SetReadingListPageRead(ctx, params)
	default:
		return domain.ErrReadingListInvalidArgument
	}
	if err == nil && n == 0 {
		return domain.ErrReadingListPageUnavailable
	}
	return err
}
