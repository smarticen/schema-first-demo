package biz

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
)

// Only the authenticated account can select a reader. Revalidate membership in
// the same transaction as the list, including calls made outside the transport.
type readerLists struct {
	domain.ReadingListActions
	store domain.ReadingListStore
}

func withReaderLists[T any](ctx context.Context, work *Workspace, space string, version int64,
	run func(context.Context, readerLists) (T, error),
) (T, error) {
	var result T
	owner := User(ctx).Email
	if owner == "" {
		return result, LoginRequired()
	}
	store := work.readerLists(domain.MemberScope{SpaceID: space, OwnerEmail: owner, Version: version})
	lists := readerLists{domain.NewReadingListUsecase(store), store}
	err := lists.InTx(ctx, func(ctx context.Context) error {
		if err := work.requireMemberPermission(ctx, space, "wiki:read"); err != nil {
			return err
		}
		var err error
		result, err = run(ctx, lists)
		return err
	})
	return discardOnError(result, err)
}

func readingTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 80 {
		return "", domain.ErrReadingListInvalidArgument
	}
	return title, nil
}

func (work *Workspace) CreateReadingList(ctx context.Context, space, title, firstPage string) (*domain.ReadingList, error) {
	return withReaderLists(ctx, work, space, 0, func(ctx context.Context, lists readerLists) (*domain.ReadingList, error) {
		name, err := readingTitle(title)
		if err != nil {
			return nil, err
		}
		created, err := lists.CreateReadingList(ctx, &domain.ReadingList{Title: name})
		if err != nil || firstPage == "" {
			return created, err
		}
		if err := lists.store.ChangePage(ctx, created.ID, firstPage, domain.AddReadingPage); err != nil {
			return nil, err
		}
		return lists.GetReadingList(ctx, created.ID)
	})
}

func (work *Workspace) ListReadingLists(ctx context.Context, space string, opts ...aipquery.ListOption) ([]*domain.ReadingList, error) {
	return withReaderLists(ctx, work, space, 0, func(ctx context.Context, lists readerLists) ([]*domain.ReadingList, error) {
		return lists.ListReadingLists(ctx, opts...)
	})
}

func (work *Workspace) GetReadingList(ctx context.Context, space, id string) (*domain.ReadingList, error) {
	return withReaderLists(ctx, work, space, 0, func(ctx context.Context, lists readerLists) (*domain.ReadingList, error) {
		return lists.GetReadingList(ctx, uuidFrom(id))
	})
}

// The SQL compare-and-swap is authoritative even if another tab commits
// between this read and our write. No child operation commits on its own.
func (work *Workspace) editReadingList(ctx context.Context, space, id string, version int64,
	edit func(context.Context, readerLists, *domain.ReadingList) (*domain.ReadingList, error),
) (*domain.ReadingList, error) {
	if version < 1 {
		return nil, domain.ErrReadingListInvalidArgument
	}
	return withReaderLists(ctx, work, space, version, func(ctx context.Context, lists readerLists) (*domain.ReadingList, error) {
		list, err := lists.GetReadingList(ctx, uuidFrom(id))
		if err != nil {
			return nil, err
		}
		if list.Version != version {
			return nil, domain.ErrReadingListConflict
		}
		return edit(ctx, lists, list)
	})
}

func (work *Workspace) UpdateReadingList(ctx context.Context, space, id string, version int64, title string) (*domain.ReadingList, error) {
	return work.editReadingList(ctx, space, id, version, func(ctx context.Context, lists readerLists, list *domain.ReadingList) (*domain.ReadingList, error) {
		name, err := readingTitle(title)
		if err != nil {
			return nil, err
		}
		list.Title = name
		updated, err := lists.UpdateReadingList(ctx, list)
		if err != nil {
			return nil, err
		}
		updated.Pages = list.Pages
		return updated, nil
	})
}

func (work *Workspace) DeleteReadingList(ctx context.Context, space, id string, version int64) error {
	_, err := work.editReadingList(ctx, space, id, version, func(ctx context.Context, lists readerLists, list *domain.ReadingList) (*domain.ReadingList, error) {
		return nil, lists.DeleteReadingList(ctx, list.ID)
	})
	return err
}

func (work *Workspace) ChangeReadingListPage(ctx context.Context, space, id string, version int64, pageID string, action domain.ReadingPageAction) (*domain.ReadingList, error) {
	return work.editReadingList(ctx, space, id, version, func(ctx context.Context, lists readerLists, list *domain.ReadingList) (*domain.ReadingList, error) {
		index := slices.IndexFunc(list.Pages, func(page domain.ReadingListPage) bool { return page.PageID == pageID })
		switch action {
		case domain.AddReadingPage:
			if index >= 0 {
				return list, nil // Saving twice preserves this list's progress and order.
			}
		case domain.MarkReadingPageRead, domain.MarkReadingPageUnread, domain.RemoveReadingPage:
			if index < 0 {
				return nil, domain.ErrReadingListPageUnavailable
			}
			if action != domain.RemoveReadingPage && list.Pages[index].Read == (action == domain.MarkReadingPageRead) {
				return list, nil
			}
		default:
			return nil, domain.ErrReadingListInvalidArgument
		}
		if _, err := lists.UpdateReadingList(ctx, list); err != nil {
			return nil, err
		}
		if err := lists.store.ChangePage(ctx, list.ID, pageID, action); err != nil {
			return nil, err
		}
		return lists.GetReadingList(ctx, list.ID)
	})
}
