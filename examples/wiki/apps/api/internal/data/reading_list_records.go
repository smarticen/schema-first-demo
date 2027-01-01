package data

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	db "example.com/wiki/internal/queries"
	"github.com/google/uuid"
)

// Keep the actor and the expected version out of the mutable record.
type scopedReadingListRepo struct {
	data  *Data
	scope domain.MemberScope
}

var _ domain.ReadingListRepo = (*scopedReadingListRepo)(nil)

func (r *scopedReadingListRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func decodeReadingList(row db.ReadingList) (*domain.ReadingList, error) {
	id, err := uuid.Parse(row.ID)
	if err != nil {
		return nil, err
	}
	created, err := time.Parse(time.RFC3339Nano, row.CreatedAt)
	if err != nil {
		return nil, err
	}
	updated, err := time.Parse(time.RFC3339Nano, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &domain.ReadingList{ID: id, SpaceID: row.SpaceID, Title: row.Title, Version: row.Version,
		CreatedAt: created, UpdatedAt: updated}, nil
}

func (r *scopedReadingListRepo) CreateReadingList(ctx context.Context, item *domain.ReadingList) (*domain.ReadingList, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	row, err := r.data.Q(ctx).CreateReadingList(ctx, db.CreateReadingListParams{
		ID: uuid.Must(uuid.NewV7()).String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail,
		Title: item.Title, CreatedAt: now, UpdatedAt: now,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrReadingListDuplicate
	}
	if err != nil {
		return nil, err
	}
	return decodeReadingList(row)
}

func (r *scopedReadingListRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.ReadingList, error) {
	row, err := r.data.Q(ctx).GetReadingList(ctx, db.GetReadingListParams{
		ID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrReadingListNotFound
	}
	if err != nil {
		return nil, err
	}
	return decodeReadingList(row)
}

func (r *scopedReadingListRepo) ListReadingLists(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.ReadingList, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, option := range opts {
		option(&options)
	}
	if options.Limit < 1 || options.Limit > 101 || options.Offset < 0 {
		return nil, domain.ErrReadingListInvalidArgument
	}
	rows, err := r.data.Q(ctx).ListReadingLists(ctx, db.ListReadingListsParams{
		SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail, Limit: int64(options.Limit), Offset: int64(options.Offset),
	})
	if err != nil {
		return nil, err
	}
	items := make([]*domain.ReadingList, 0, len(rows))
	for _, row := range rows {
		list, err := decodeReadingList(row)
		if err != nil {
			return nil, err
		}
		items = append(items, list)
	}
	return items, nil
}

func (r *scopedReadingListRepo) UpdateReadingList(ctx context.Context, item *domain.ReadingList) (*domain.ReadingList, error) {
	row, err := r.data.Q(ctx).UpdateReadingList(ctx, db.UpdateReadingListParams{
		ID: item.ID.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail, Version: r.scope.Version,
		Title: item.Title, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrReadingListConflict
	}
	if uniqueViolation(err) {
		return nil, domain.ErrReadingListDuplicate
	}
	if err != nil {
		return nil, err
	}
	return decodeReadingList(row)
}

func (r *scopedReadingListRepo) DeleteReadingList(ctx context.Context, id uuid.UUID) error {
	n, err := r.data.Q(ctx).DeleteReadingList(ctx, db.DeleteReadingListParams{
		ID: id.String(), SpaceID: r.scope.SpaceID, OwnerEmail: r.scope.OwnerEmail, Version: r.scope.Version,
	})
	if err == nil && n == 0 {
		return domain.ErrReadingListConflict
	}
	return err
}
