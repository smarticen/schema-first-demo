package data

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	db "example.com/wiki/internal/queries"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// The INSERT and both SELECTs share one projection. Its sqlc parameter type
// has a stable name even when sqlc inflects the table name differently or
// infers a dedicated GetSpaceByIDRow for a subset of columns.
type spaceRow db.CreateSpaceParams

func toBizSpace(po spaceRow) (*domain.Space, error) {
	id, err := uuid.Parse(po.ID)
	if err != nil {
		return nil, err
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, po.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339Nano, po.UpdatedAt)
	return &domain.Space{
		ID:              id,
		Slug:            po.Slug,
		Name:            po.Name,
		Description:     po.Description,
		RefreshSchedule: po.RefreshSchedule,
		Version:         po.Version,
		Status:          domain.SpaceStatus(po.Status),
		CreatedAt:       createdAt,
		UpdatedAt:       updatedAt,
	}, nil
}

var spaceAIPColumns = map[string]aipquery.Column{
	"id":               {Column: "\"id\"", Kind: aipquery.ColString},
	"slug":             {Column: "\"slug\"", Kind: aipquery.ColString, FilterOnly: true},
	"name":             {Column: "\"name\"", Kind: aipquery.ColString},
	"refresh_schedule": {Column: "\"refresh_schedule\"", Kind: aipquery.ColString, FilterOnly: true},
	"created_at":       {Column: "\"created_at\"", Kind: aipquery.ColTimestamp},
	"updated_at":       {Column: "\"updated_at\"", Kind: aipquery.ColTimestamp},
}

type spaceRepo struct {
	data *Data
}

func (r *spaceRepo) writeError(err error) error {
	if r.data.dialect == "postgres" {
		return resourceWriteError(err, false, domain.ErrSpaceInvalidArgument)
	}
	if e, ok := errors.AsType[*sqlite.Error](err); ok && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return domain.ErrSpaceInvalidArgument
	}
	return err
}

// NewSpaceRepo creates a SpaceRepo backed by sqlc and parameterized AIP SQL.
func NewSpaceRepo(data *Data) domain.SpaceRepo {
	return &spaceRepo{data: data}
}

// InTx binds repository queries and application hooks to the same transaction.
func (r *spaceRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func (r *spaceRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Space, error) {
	po, err := r.data.Q(ctx).GetSpaceByID(ctx, id.String())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrSpaceNotFound
		}
		return nil, err
	}
	return toBizSpace(spaceRow{
		ID:              po.ID,
		Slug:            po.Slug,
		Name:            po.Name,
		Description:     po.Description,
		RefreshSchedule: po.RefreshSchedule,
		Version:         po.Version,
		Status:          po.Status,
		CreatedAt:       po.CreatedAt,
		UpdatedAt:       po.UpdatedAt,
	})
}

func (r *spaceRepo) ListSpaces(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.Space, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, domain.ErrSpaceInvalidArgument
	}
	var baseWhere []string
	var baseArgs []any
	baseWhere = append(baseWhere, "status = 1")
	if value := domain.VisibleSpaces(ctx); value != "" {
		statement := db.VisibleSpaces
		if r.data.dialect == "postgres" {
			statement = db.PostgresStatement(statement)
		}
		baseWhere = append(baseWhere, "id IN (\n"+statement+"\n)")
		baseArgs = append(baseArgs, value)
	}
	query, args, err := aipquery.BuildListSQL(
		r.data.dialect,
		"\"spaces\"",
		[]string{"\"id\"", "\"slug\"", "\"name\"", "\"description\"", "\"refresh_schedule\"", "\"version\"", "\"status\"", "\"created_at\"", "\"updated_at\""},
		baseWhere,
		baseArgs,
		spaceAIPColumns,
		options.Filter,
		options.OrderBy,
		options.Limit,
		options.Offset,
	)
	if err != nil {
		return nil, err
	}
	rows, err := r.data.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]*domain.Space, 0)
	for rows.Next() {
		var po spaceRow
		if err := rows.Scan(&po.ID, &po.Slug, &po.Name, &po.Description, &po.RefreshSchedule, &po.Version, &po.Status, &po.CreatedAt, &po.UpdatedAt); err != nil {
			return nil, err
		}
		item, err := toBizSpace(po)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *spaceRepo) CreateSpace(ctx context.Context, item *domain.Space) (*domain.Space, error) {
	now := time.Now().UTC()
	id := uuid.Must(uuid.NewV7())
	ts := now.Format(time.RFC3339Nano)
	if item.Version == 0 {
		item.Version = 1
	}
	err := r.data.Q(ctx).CreateSpace(ctx, db.CreateSpaceParams{
		ID:              id.String(),
		Slug:            item.Slug,
		Name:            item.Name,
		Description:     item.Description,
		RefreshSchedule: item.RefreshSchedule,
		Version:         item.Version,
		Status:          int64(domain.SpaceStatusActive),
		CreatedAt:       ts,
		UpdatedAt:       ts,
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	return &domain.Space{
		ID:              id,
		Slug:            item.Slug,
		Name:            item.Name,
		Description:     item.Description,
		RefreshSchedule: item.RefreshSchedule,
		Version:         item.Version,
		Status:          domain.SpaceStatusActive,
		CreatedAt:       now,
		UpdatedAt:       now,
	}, nil
}

func (r *spaceRepo) UpdateSpace(ctx context.Context, item *domain.Space) (*domain.Space, error) {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).UpdateSpace(ctx, db.UpdateSpaceParams{
		Name:            item.Name,
		Description:     item.Description,
		RefreshSchedule: item.RefreshSchedule,
		Version:         item.Version,
		UpdatedAt:       now.Format(time.RFC3339Nano),
		ID:              item.ID.String(),
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	if affected == 0 {
		if _, err := r.FindByID(ctx, item.ID); err == nil {
			return nil, kratoserrors.Conflict("VERSION_CONFLICT", "space version conflict")
		} else if !errors.Is(err, domain.ErrSpaceNotFound) {
			return nil, err
		}
		return nil, domain.ErrSpaceNotFound
	}
	return r.FindByID(ctx, item.ID)
}

func (r *spaceRepo) DeleteSpace(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).SoftDeleteSpace(ctx, db.SoftDeleteSpaceParams{
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        id.String(),
	})
	if err != nil {
		if r.data.dialect == "postgres" {
			return resourceWriteError(err, true, domain.ErrSpaceInvalidArgument)
		}
		return err
	}
	if affected == 0 {
		return domain.ErrSpaceNotFound
	}
	return nil
}
