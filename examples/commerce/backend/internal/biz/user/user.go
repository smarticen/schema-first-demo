package user

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/commerce/backend/internal/biz/mapper"
	gendb "example.com/commerce/gen/go/db"
	commonv1 "example.com/commerce/gen/go/proto/common/v1"
	userv1 "example.com/commerce/gen/go/proto/user/v1"
	sfgen "example.com/commerce/gen/go/sf"
	userv1sf "example.com/commerce/gen/go/sf/user/v1"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ userv1sf.UserUsecase = (*Biz)(nil)

type Biz struct {
	queries gendb.Querier
	events  userv1sf.UserServiceEventPublisher
	cache   sfgen.CacheStore
	mapper  mapper.ConverterImpl
}

func New(queries gendb.Querier, events userv1sf.UserServiceEventPublisher, cacheStore sfgen.CacheStore) *Biz {
	return &Biz{queries: queries, events: events, cache: cacheStore}
}

func (b *Biz) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.CreateUserResponse, error) {
	if _, err := b.queries.GetUserByEmail(ctx, req.GetEmail()); err == nil {
		return nil, userv1sf.ErrUserErrorEmailTaken(req.GetEmail())
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	now := time.Now().UTC()
	row, err := b.queries.InsertUser(ctx, gendb.InsertUserParams{
		ID:          uuid.NewString(),
		DisplayName: req.GetDisplayName(),
		Email:       req.GetEmail(),
		Phone:       req.GetPhone(),
		Role:        req.GetRole(),
		CreatedAt:   now.Format(time.RFC3339Nano),
	})
	if err != nil {
		return nil, err
	}
	if b.cache != nil {
		b.cache.InvalidatePrefix("/user.v1.UserService/ListUsers")
	}
	_ = b.events.PublishUserCreatedEvent(ctx, &userv1.UserCreatedEvent{
		UserId:     row.ID,
		Role:       row.Role,
		OccurredAt: timestamppb.New(now),
	})
	return &userv1.CreateUserResponse{User: b.mapper.ToProtoUser(row)}, nil
}

func (b *Biz) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	row, err := b.queries.GetUserByID(ctx, req.GetUserId())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, userv1sf.ErrUserErrorNotFound(req.GetUserId())
		}
		return nil, err
	}
	return &userv1.GetUserResponse{User: b.mapper.ToProtoUser(row)}, nil
}

func (b *Biz) ListUsers(ctx context.Context, req *userv1.ListUsersRequest) (*userv1.ListUsersResponse, error) {
	pageSize := int64(20)
	if req.GetPage() != nil && req.GetPage().GetPageSize() > 0 {
		pageSize = int64(req.GetPage().GetPageSize())
	}
	rows, err := b.queries.ListUsers(ctx, gendb.ListUsersParams{Limit: pageSize, Offset: 0})
	if err != nil {
		return nil, err
	}
	total, err := b.queries.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]*userv1.User, 0, len(rows))
	for _, r := range rows {
		users = append(users, b.mapper.ToProtoUser(r))
	}
	return &userv1.ListUsersResponse{
		Users:    users,
		PageInfo: &commonv1.PageInfo{TotalCount: int32(total)},
	}, nil
}
