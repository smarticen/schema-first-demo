package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	db "example.com/wiki/internal/queries"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

// The INSERT and both SELECTs share one projection. Its sqlc parameter type
// has a stable name even when sqlc inflects the table name differently or
// infers a dedicated GetMetaSchemaByIDRow for a subset of columns.
type metaSchemaRow db.CreateMetaSchemaParams

func toBizMetaSchema(po metaSchemaRow) (*domain.MetaSchema, error) {
	id, err := uuid.Parse(po.ID)
	if err != nil {
		return nil, err
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, po.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339Nano, po.UpdatedAt)
	var propertiesVal json.RawMessage
	_ = decodeJSON(po.Properties, &propertiesVal)
	var blocksVal json.RawMessage
	_ = decodeJSON(po.Blocks, &blocksVal)
	var questionsVal json.RawMessage
	_ = decodeJSON(po.Questions, &questionsVal)
	var orderedSetsVal json.RawMessage
	_ = decodeJSON(po.OrderedSets, &orderedSetsVal)
	return &domain.MetaSchema{
		ID:             id,
		SpaceId:        po.SpaceID,
		SchemaKey:      po.SchemaKey,
		Title:          po.Title,
		Version:        po.Version,
		Properties:     propertiesVal,
		Blocks:         blocksVal,
		Kind:           po.Kind,
		InstancePolicy: po.InstancePolicy,
		InstanceList:   po.InstanceList,
		Hint:           po.Hint,
		Backfill:       po.Backfill != 0,
		Questions:      questionsVal,
		OrderedSets:    orderedSetsVal,
		CoverageReview: po.CoverageReview,
		Status:         domain.MetaSchemaStatus(po.Status),
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}, nil
}

var metaSchemaAIPColumns = map[string]aipquery.Column{
	"id":         {Column: "\"id\"", Kind: aipquery.ColString},
	"space_id":   {Column: "\"space_id\"", Kind: aipquery.ColString, FilterOnly: true},
	"schema_key": {Column: "\"schema_key\"", Kind: aipquery.ColString, FilterOnly: true},
	"title":      {Column: "\"title\"", Kind: aipquery.ColString},
	"created_at": {Column: "\"created_at\"", Kind: aipquery.ColTimestamp},
	"updated_at": {Column: "\"updated_at\"", Kind: aipquery.ColTimestamp},
}

type metaSchemaRepo struct {
	data *Data
}

func (r *metaSchemaRepo) writeError(err error) error {
	if r.data.dialect == "postgres" {
		return resourceWriteError(err, false, domain.ErrMetaSchemaInvalidArgument)
	}
	return err
}

// NewMetaSchemaRepo creates a MetaSchemaRepo backed by sqlc and parameterized AIP SQL.
func NewMetaSchemaRepo(data *Data) domain.MetaSchemaRepo {
	return &metaSchemaRepo{data: data}
}

// InTx binds repository queries and application hooks to the same transaction.
func (r *metaSchemaRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func (r *metaSchemaRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.MetaSchema, error) {
	po, err := r.data.Q(ctx).GetMetaSchemaByID(ctx, id.String())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrMetaSchemaNotFound
		}
		return nil, err
	}
	return toBizMetaSchema(metaSchemaRow{
		ID:             po.ID,
		SpaceID:        po.SpaceID,
		SchemaKey:      po.SchemaKey,
		Title:          po.Title,
		Version:        po.Version,
		Properties:     po.Properties,
		Blocks:         po.Blocks,
		Kind:           po.Kind,
		InstancePolicy: po.InstancePolicy,
		InstanceList:   po.InstanceList,
		Hint:           po.Hint,
		Backfill:       po.Backfill,
		Questions:      po.Questions,
		OrderedSets:    po.OrderedSets,
		CoverageReview: po.CoverageReview,
		Status:         po.Status,
		CreatedAt:      po.CreatedAt,
		UpdatedAt:      po.UpdatedAt,
	})
}

func (r *metaSchemaRepo) ListMetaSchemas(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.MetaSchema, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, domain.ErrMetaSchemaInvalidArgument
	}
	var baseWhere []string
	var baseArgs []any
	baseWhere = append(baseWhere, "status = 1")
	if options.ScopeValue != "" {
		// The optional visibility predicate may already have bound $1.
		baseArgs = append(baseArgs, options.ScopeValue)
		baseWhere = append(baseWhere, "space_id = "+aipquery.Placeholder(r.data.dialect, len(baseArgs)))
	}
	query, args, err := aipquery.BuildListSQL(
		r.data.dialect,
		"\"meta_schemas\"",
		[]string{"\"id\"", "\"space_id\"", "\"schema_key\"", "\"title\"", "\"version\"", "\"properties\"", "\"blocks\"", "\"kind\"", "\"instance_policy\"", "\"instance_list\"", "\"hint\"", "\"backfill\"", "\"questions\"", "\"ordered_sets\"", "\"coverage_review\"", "\"status\"", "\"created_at\"", "\"updated_at\""},
		baseWhere,
		baseArgs,
		metaSchemaAIPColumns,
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

	items := make([]*domain.MetaSchema, 0)
	for rows.Next() {
		var po metaSchemaRow
		if err := rows.Scan(&po.ID, &po.SpaceID, &po.SchemaKey, &po.Title, &po.Version, &po.Properties, &po.Blocks, &po.Kind, &po.InstancePolicy, &po.InstanceList, &po.Hint, &po.Backfill, &po.Questions, &po.OrderedSets, &po.CoverageReview, &po.Status, &po.CreatedAt, &po.UpdatedAt); err != nil {
			return nil, err
		}
		item, err := toBizMetaSchema(po)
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

func (r *metaSchemaRepo) CreateMetaSchema(ctx context.Context, item *domain.MetaSchema) (*domain.MetaSchema, error) {
	now := time.Now().UTC()
	id := uuid.Must(uuid.NewV7())
	ts := now.Format(time.RFC3339Nano)
	if item.Version == 0 {
		item.Version = 1
	}
	var backfillDB int64
	if item.Backfill {
		backfillDB = 1
	}
	err := r.data.Q(ctx).CreateMetaSchema(ctx, db.CreateMetaSchemaParams{
		ID:             id.String(),
		SpaceID:        item.SpaceId,
		SchemaKey:      item.SchemaKey,
		Title:          item.Title,
		Version:        item.Version,
		Properties:     encodeJSONText(item.Properties, "[]"),
		Blocks:         encodeJSONText(item.Blocks, "[]"),
		Kind:           item.Kind,
		InstancePolicy: item.InstancePolicy,
		InstanceList:   item.InstanceList,
		Hint:           item.Hint,
		Backfill:       backfillDB,
		Questions:      encodeJSONText(item.Questions, "[]"),
		OrderedSets:    encodeJSONText(item.OrderedSets, "[]"),
		CoverageReview: item.CoverageReview,
		Status:         int64(domain.MetaSchemaStatusActive),
		CreatedAt:      ts,
		UpdatedAt:      ts,
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	return &domain.MetaSchema{
		ID:             id,
		SpaceId:        item.SpaceId,
		SchemaKey:      item.SchemaKey,
		Title:          item.Title,
		Version:        item.Version,
		Properties:     item.Properties,
		Blocks:         item.Blocks,
		Kind:           item.Kind,
		InstancePolicy: item.InstancePolicy,
		InstanceList:   item.InstanceList,
		Hint:           item.Hint,
		Backfill:       item.Backfill,
		Questions:      item.Questions,
		OrderedSets:    item.OrderedSets,
		CoverageReview: item.CoverageReview,
		Status:         domain.MetaSchemaStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func (r *metaSchemaRepo) UpdateMetaSchema(ctx context.Context, item *domain.MetaSchema) (*domain.MetaSchema, error) {
	now := time.Now().UTC()
	var backfillDB int64
	if item.Backfill {
		backfillDB = 1
	}
	affected, err := r.data.Q(ctx).UpdateMetaSchema(ctx, db.UpdateMetaSchemaParams{
		Title:          item.Title,
		Properties:     encodeJSONText(item.Properties, "[]"),
		Blocks:         encodeJSONText(item.Blocks, "[]"),
		Kind:           item.Kind,
		InstancePolicy: item.InstancePolicy,
		InstanceList:   item.InstanceList,
		Hint:           item.Hint,
		Backfill:       backfillDB,
		Questions:      encodeJSONText(item.Questions, "[]"),
		OrderedSets:    encodeJSONText(item.OrderedSets, "[]"),
		CoverageReview: item.CoverageReview,
		Version:        item.Version,
		UpdatedAt:      now.Format(time.RFC3339Nano),
		ID:             item.ID.String(),
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	if affected == 0 {
		if _, err := r.FindByID(ctx, item.ID); err == nil {
			return nil, kratoserrors.Conflict("VERSION_CONFLICT", "meta_schema version conflict")
		} else if !errors.Is(err, domain.ErrMetaSchemaNotFound) {
			return nil, err
		}
		return nil, domain.ErrMetaSchemaNotFound
	}
	return r.FindByID(ctx, item.ID)
}

func (r *metaSchemaRepo) DeleteMetaSchema(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).SoftDeleteMetaSchema(ctx, db.SoftDeleteMetaSchemaParams{
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        id.String(),
	})
	if err != nil {
		if r.data.dialect == "postgres" {
			return resourceWriteError(err, true, domain.ErrMetaSchemaInvalidArgument)
		}
		return err
	}
	if affected == 0 {
		return domain.ErrMetaSchemaNotFound
	}
	return nil
}
