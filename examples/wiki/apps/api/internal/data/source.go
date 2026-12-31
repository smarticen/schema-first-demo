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

// The INSERT and both SELECTs share one projection. Its sqlc parameter type
// has a stable name even when sqlc inflects the table name differently or
// infers a dedicated GetSourceByIDRow for a subset of columns.
type sourceRow db.CreateSourceParams

func toBizSource(po sourceRow) (*domain.Source, error) {
	id, err := uuid.Parse(po.ID)
	if err != nil {
		return nil, err
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, po.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339Nano, po.UpdatedAt)
	var tagsVal []string
	_ = decodeJSON(po.Tags, &tagsVal)
	var configVal map[string]string
	_ = decodeJSON(po.Config, &configVal)
	return &domain.Source{
		ID:         id,
		SpaceId:    po.SpaceID,
		Name:       po.Name,
		SourceType: po.SourceType,
		Tags:       tagsVal,
		Config:     configVal,
		SyncCursor: po.SyncCursor,
		Status:     domain.SourceStatus(po.Status),
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}, nil
}

var sourceAIPColumns = map[string]aipquery.Column{
	"id":          {Column: "\"id\"", Kind: aipquery.ColString},
	"space_id":    {Column: "\"space_id\"", Kind: aipquery.ColString, FilterOnly: true},
	"name":        {Column: "\"name\"", Kind: aipquery.ColString},
	"source_type": {Column: "\"source_type\"", Kind: aipquery.ColString, FilterOnly: true},
	"created_at":  {Column: "\"created_at\"", Kind: aipquery.ColTimestamp},
	"updated_at":  {Column: "\"updated_at\"", Kind: aipquery.ColTimestamp},
}

type sourceRepo struct {
	data *Data
}

func (r *sourceRepo) writeError(err error) error {
	if r.data.dialect == "postgres" {
		return resourceWriteError(err, false, domain.ErrSourceInvalidArgument)
	}
	return err
}

// NewSourceRepo creates a SourceRepo backed by sqlc and parameterized AIP SQL.
func NewSourceRepo(data *Data) domain.SourceRepo {
	return &sourceRepo{data: data}
}

// InTx binds repository queries and application hooks to the same transaction.
func (r *sourceRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func (r *sourceRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Source, error) {
	po, err := r.data.Q(ctx).GetSourceByID(ctx, id.String())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrSourceNotFound
		}
		return nil, err
	}
	return toBizSource(sourceRow{
		ID:         po.ID,
		SpaceID:    po.SpaceID,
		Name:       po.Name,
		SourceType: po.SourceType,
		Tags:       po.Tags,
		Config:     po.Config,
		SyncCursor: po.SyncCursor,
		Status:     po.Status,
		CreatedAt:  po.CreatedAt,
		UpdatedAt:  po.UpdatedAt,
	})
}

func (r *sourceRepo) ListSources(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.Source, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, domain.ErrSourceInvalidArgument
	}
	var baseWhere []string
	var baseArgs []any
	baseWhere = append(baseWhere, "status = 1")
	if value := domain.VisibleSources(ctx); value != "" {
		statement := db.VisibleSources
		if r.data.dialect == "postgres" {
			statement = db.PostgresStatement(statement)
		}
		baseWhere = append(baseWhere, "id IN (\n"+statement+"\n)")
		baseArgs = append(baseArgs, value)
	}
	if options.ScopeValue != "" {
		// The optional visibility predicate may already have bound $1.
		baseArgs = append(baseArgs, options.ScopeValue)
		baseWhere = append(baseWhere, "space_id = "+aipquery.Placeholder(r.data.dialect, len(baseArgs)))
	}
	query, args, err := aipquery.BuildListSQL(
		r.data.dialect,
		"\"sources\"",
		[]string{"\"id\"", "\"space_id\"", "\"name\"", "\"source_type\"", "\"tags\"", "\"config\"", "\"sync_cursor\"", "\"status\"", "\"created_at\"", "\"updated_at\""},
		baseWhere,
		baseArgs,
		sourceAIPColumns,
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

	items := make([]*domain.Source, 0)
	for rows.Next() {
		var po sourceRow
		if err := rows.Scan(&po.ID, &po.SpaceID, &po.Name, &po.SourceType, &po.Tags, &po.Config, &po.SyncCursor, &po.Status, &po.CreatedAt, &po.UpdatedAt); err != nil {
			return nil, err
		}
		item, err := toBizSource(po)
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

func (r *sourceRepo) CreateSource(ctx context.Context, item *domain.Source) (*domain.Source, error) {
	now := time.Now().UTC()
	id := uuid.Must(uuid.NewV7())
	ts := now.Format(time.RFC3339Nano)
	err := r.data.Q(ctx).CreateSource(ctx, db.CreateSourceParams{
		ID:         id.String(),
		SpaceID:    item.SpaceId,
		Name:       item.Name,
		SourceType: item.SourceType,
		Tags:       encodeJSONText(item.Tags, "[]"),
		Config:     encodeJSONText(item.Config, "{}"),
		SyncCursor: item.SyncCursor,
		Status:     int64(domain.SourceStatusActive),
		CreatedAt:  ts,
		UpdatedAt:  ts,
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	return &domain.Source{
		ID:         id,
		SpaceId:    item.SpaceId,
		Name:       item.Name,
		SourceType: item.SourceType,
		Tags:       item.Tags,
		Config:     item.Config,
		SyncCursor: item.SyncCursor,
		Status:     domain.SourceStatusActive,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

func (r *sourceRepo) UpdateSource(ctx context.Context, item *domain.Source) (*domain.Source, error) {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).UpdateSource(ctx, db.UpdateSourceParams{
		Name:       item.Name,
		SourceType: item.SourceType,
		Tags:       encodeJSONText(item.Tags, "[]"),
		Config:     encodeJSONText(item.Config, "{}"),
		SyncCursor: item.SyncCursor,
		UpdatedAt:  now.Format(time.RFC3339Nano),
		ID:         item.ID.String(),
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	if affected == 0 {
		return nil, domain.ErrSourceNotFound
	}
	return r.FindByID(ctx, item.ID)
}

func (r *sourceRepo) DeleteSource(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).SoftDeleteSource(ctx, db.SoftDeleteSourceParams{
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        id.String(),
	})
	if err != nil {
		if r.data.dialect == "postgres" {
			return resourceWriteError(err, true, domain.ErrSourceInvalidArgument)
		}
		return err
	}
	if affected == 0 {
		return domain.ErrSourceNotFound
	}
	return nil
}
