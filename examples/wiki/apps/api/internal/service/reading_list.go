package service

import (
	"context"

	wikiv1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"go.einride.tech/aip/pagination"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func readingListReply(list *domain.ReadingList) *wikiv1.ReadingList {
	out := &wikiv1.ReadingList{
		Id: list.ID.String(), SpaceId: list.SpaceID, Title: list.Title, Version: list.Version,
		CreatedAt: timestamppb.New(list.CreatedAt), UpdatedAt: timestamppb.New(list.UpdatedAt),
	}
	for _, page := range list.Pages {
		out.Pages = append(out.Pages, &wikiv1.ReadingListPage{PageId: page.PageID, PageKey: page.PageKey, Title: page.Title, Read: page.Read})
	}
	return out
}

func readingListResult(list *domain.ReadingList, err error) (*wikiv1.ReadingList, error) {
	if err != nil {
		return nil, err
	}
	return readingListReply(list), nil
}

func (s *WikiService) CreateReadingList(ctx context.Context, req *wikiv1.CreateReadingListRequest) (*wikiv1.ReadingList, error) {
	return readingListResult(s.app.CreateReadingList(ctx, req.GetSpaceId(), req.GetTitle(), req.GetFirstPageId()))
}

func (s *WikiService) GetReadingList(ctx context.Context, req *wikiv1.GetReadingListRequest) (*wikiv1.ReadingList, error) {
	return readingListResult(s.app.GetReadingList(ctx, req.GetSpaceId(), req.GetId()))
}

func (s *WikiService) ListReadingLists(ctx context.Context, req *wikiv1.ListReadingListsRequest) (*wikiv1.ListReadingListsResponse, error) {
	if req.GetPageSize() == 0 {
		req = proto.CloneOf(req)
		req.PageSize = 20
	}
	token, err := pagination.ParsePageToken(req)
	if err != nil || req.PageSize < 1 || req.PageSize > 100 {
		return nil, domain.ErrReadingListInvalidArgument
	}
	lists, err := s.app.ListReadingLists(ctx, req.GetSpaceId(), aipquery.ListLimit(int(req.PageSize)+1), aipquery.ListOffset(int(token.Offset)))
	if err != nil {
		return nil, err
	}
	items, next := aipquery.Page(req, token, lists, readingListReply)
	return &wikiv1.ListReadingListsResponse{ReadingLists: items, NextPageToken: next}, nil
}

func (s *WikiService) UpdateReadingList(ctx context.Context, req *wikiv1.UpdateReadingListRequest) (*wikiv1.ReadingList, error) {
	return readingListResult(s.app.UpdateReadingList(ctx, req.GetSpaceId(), req.GetId(), req.GetVersion(), req.GetTitle()))
}

func (s *WikiService) DeleteReadingList(ctx context.Context, req *wikiv1.DeleteReadingListRequest) (*emptypb.Empty, error) {
	if err := s.app.DeleteReadingList(ctx, req.GetSpaceId(), req.GetId(), req.GetVersion()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *WikiService) ChangeReadingListPage(ctx context.Context, req *wikiv1.ChangeReadingListPageRequest) (*wikiv1.ReadingList, error) {
	var action domain.ReadingPageAction
	switch req.GetAction() {
	case wikiv1.ReadingListPageAction_READING_LIST_PAGE_ACTION_ADD:
		action = domain.AddReadingPage
	case wikiv1.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_READ:
		action = domain.MarkReadingPageRead
	case wikiv1.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_UNREAD:
		action = domain.MarkReadingPageUnread
	case wikiv1.ReadingListPageAction_READING_LIST_PAGE_ACTION_REMOVE:
		action = domain.RemoveReadingPage
	default:
		return nil, domain.ErrReadingListInvalidArgument
	}
	return readingListResult(s.app.ChangeReadingListPage(ctx, req.GetSpaceId(), req.GetId(), req.GetVersion(), req.GetPageId(), action))
}
