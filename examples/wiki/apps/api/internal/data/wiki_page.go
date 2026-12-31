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
// infers a dedicated GetWikiPageByIDRow for a subset of columns.
type wikiPageRow db.CreateWikiPageParams

func toBizWikiPage(po wikiPageRow) (*domain.WikiPage, error) {
	id, err := uuid.Parse(po.ID)
	if err != nil {
		return nil, err
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, po.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339Nano, po.UpdatedAt)
	var sourceRefsVal []string
	_ = decodeJSON(po.SourceRefs, &sourceRefsVal)
	var attributesVal map[string]string
	_ = decodeJSON(po.Attributes, &attributesVal)
	var entriesVal json.RawMessage
	_ = decodeJSON(po.Entries, &entriesVal)
	var comparisonsVal map[string]string
	_ = decodeJSON(po.Comparisons, &comparisonsVal)
	var attributeFactsVal json.RawMessage
	_ = decodeJSON(po.AttributeFacts, &attributeFactsVal)
	return &domain.WikiPage{
		ID:             id,
		SpaceId:        po.SpaceID,
		PageKey:        po.PageKey,
		Title:          po.Title,
		Summary:        po.Summary,
		MarkdownBody:   po.MarkdownBody,
		Version:        po.Version,
		SourceRefs:     sourceRefsVal,
		SchemaId:       po.SchemaID,
		Attributes:     attributesVal,
		Entries:        entriesVal,
		Archived:       po.Archived != 0,
		IdentityKey:    po.IdentityKey,
		Quality:        po.Quality,
		Comparisons:    comparisonsVal,
		AttributeFacts: attributeFactsVal,
		TopicId:        po.TopicID,
		Status:         domain.WikiPageStatus(po.Status),
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}, nil
}

var wikiPageAIPColumns = map[string]aipquery.Column{
	"id":         {Column: "\"id\"", Kind: aipquery.ColString},
	"space_id":   {Column: "\"space_id\"", Kind: aipquery.ColString, FilterOnly: true},
	"page_key":   {Column: "\"page_key\"", Kind: aipquery.ColString, FilterOnly: true},
	"title":      {Column: "\"title\"", Kind: aipquery.ColString},
	"created_at": {Column: "\"created_at\"", Kind: aipquery.ColTimestamp},
	"updated_at": {Column: "\"updated_at\"", Kind: aipquery.ColTimestamp},
}

type wikiPageRepo struct {
	data *Data
}

func (r *wikiPageRepo) writeError(err error) error {
	if r.data.dialect == "postgres" {
		return resourceWriteError(err, false, domain.ErrWikiPageInvalidArgument)
	}
	return err
}

// NewWikiPageRepo creates a WikiPageRepo backed by sqlc and parameterized AIP SQL.
func NewWikiPageRepo(data *Data) domain.WikiPageRepo {
	return &wikiPageRepo{data: data}
}

// InTx binds repository queries and application hooks to the same transaction.
func (r *wikiPageRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func (r *wikiPageRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.WikiPage, error) {
	po, err := r.data.Q(ctx).GetWikiPageByID(ctx, id.String())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrWikiPageNotFound
		}
		return nil, err
	}
	return toBizWikiPage(wikiPageRow{
		ID:             po.ID,
		SpaceID:        po.SpaceID,
		PageKey:        po.PageKey,
		Title:          po.Title,
		Summary:        po.Summary,
		MarkdownBody:   po.MarkdownBody,
		Version:        po.Version,
		SourceRefs:     po.SourceRefs,
		SchemaID:       po.SchemaID,
		Attributes:     po.Attributes,
		Entries:        po.Entries,
		Archived:       po.Archived,
		IdentityKey:    po.IdentityKey,
		Quality:        po.Quality,
		Comparisons:    po.Comparisons,
		AttributeFacts: po.AttributeFacts,
		TopicID:        po.TopicID,
		Status:         po.Status,
		CreatedAt:      po.CreatedAt,
		UpdatedAt:      po.UpdatedAt,
	})
}

func (r *wikiPageRepo) ListWikiPages(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.WikiPage, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, domain.ErrWikiPageInvalidArgument
	}
	var baseWhere []string
	var baseArgs []any
	baseWhere = append(baseWhere, "status = 1")
	if value := domain.VisibleWikiPages(ctx); value != "" {
		statement := db.VisibleWikiPages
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
		"\"wiki_pages\"",
		[]string{"\"id\"", "\"space_id\"", "\"page_key\"", "\"title\"", "\"summary\"", "\"markdown_body\"", "\"version\"", "\"source_refs\"", "\"schema_id\"", "\"attributes\"", "\"entries\"", "\"archived\"", "\"identity_key\"", "\"quality\"", "\"comparisons\"", "\"attribute_facts\"", "\"topic_id\"", "\"status\"", "\"created_at\"", "\"updated_at\""},
		baseWhere,
		baseArgs,
		wikiPageAIPColumns,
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

	items := make([]*domain.WikiPage, 0)
	for rows.Next() {
		var po wikiPageRow
		if err := rows.Scan(&po.ID, &po.SpaceID, &po.PageKey, &po.Title, &po.Summary, &po.MarkdownBody, &po.Version, &po.SourceRefs, &po.SchemaID, &po.Attributes, &po.Entries, &po.Archived, &po.IdentityKey, &po.Quality, &po.Comparisons, &po.AttributeFacts, &po.TopicID, &po.Status, &po.CreatedAt, &po.UpdatedAt); err != nil {
			return nil, err
		}
		item, err := toBizWikiPage(po)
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

func (r *wikiPageRepo) CreateWikiPage(ctx context.Context, item *domain.WikiPage) (*domain.WikiPage, error) {
	now := time.Now().UTC()
	id := uuid.Must(uuid.NewV7())
	ts := now.Format(time.RFC3339Nano)
	if item.Version == 0 {
		item.Version = 1
	}
	var archivedDB int64
	if item.Archived {
		archivedDB = 1
	}
	err := r.data.Q(ctx).CreateWikiPage(ctx, db.CreateWikiPageParams{
		ID:             id.String(),
		SpaceID:        item.SpaceId,
		PageKey:        item.PageKey,
		Title:          item.Title,
		Summary:        item.Summary,
		MarkdownBody:   item.MarkdownBody,
		Version:        item.Version,
		SourceRefs:     encodeJSONText(item.SourceRefs, "[]"),
		SchemaID:       item.SchemaId,
		Attributes:     encodeJSONText(item.Attributes, "{}"),
		Entries:        encodeJSONText(item.Entries, "[]"),
		Archived:       archivedDB,
		IdentityKey:    item.IdentityKey,
		Quality:        item.Quality,
		Comparisons:    encodeJSONText(item.Comparisons, "{}"),
		AttributeFacts: encodeJSONText(item.AttributeFacts, "[]"),
		TopicID:        item.TopicId,
		Status:         int64(domain.WikiPageStatusActive),
		CreatedAt:      ts,
		UpdatedAt:      ts,
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	return &domain.WikiPage{
		ID:             id,
		SpaceId:        item.SpaceId,
		PageKey:        item.PageKey,
		Title:          item.Title,
		Summary:        item.Summary,
		MarkdownBody:   item.MarkdownBody,
		Version:        item.Version,
		SourceRefs:     item.SourceRefs,
		SchemaId:       item.SchemaId,
		Attributes:     item.Attributes,
		Entries:        item.Entries,
		Archived:       item.Archived,
		IdentityKey:    item.IdentityKey,
		Quality:        item.Quality,
		Comparisons:    item.Comparisons,
		AttributeFacts: item.AttributeFacts,
		TopicId:        item.TopicId,
		Status:         domain.WikiPageStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

func (r *wikiPageRepo) UpdateWikiPage(ctx context.Context, item *domain.WikiPage) (*domain.WikiPage, error) {
	now := time.Now().UTC()
	var archivedDB int64
	if item.Archived {
		archivedDB = 1
	}
	affected, err := r.data.Q(ctx).UpdateWikiPage(ctx, db.UpdateWikiPageParams{
		Title:          item.Title,
		Summary:        item.Summary,
		MarkdownBody:   item.MarkdownBody,
		SourceRefs:     encodeJSONText(item.SourceRefs, "[]"),
		SchemaID:       item.SchemaId,
		Attributes:     encodeJSONText(item.Attributes, "{}"),
		Entries:        encodeJSONText(item.Entries, "[]"),
		Archived:       archivedDB,
		IdentityKey:    item.IdentityKey,
		Quality:        item.Quality,
		Comparisons:    encodeJSONText(item.Comparisons, "{}"),
		AttributeFacts: encodeJSONText(item.AttributeFacts, "[]"),
		TopicID:        item.TopicId,
		Version:        item.Version,
		UpdatedAt:      now.Format(time.RFC3339Nano),
		ID:             item.ID.String(),
	})
	if err != nil {
		return nil, r.writeError(err)
	}
	if affected == 0 {
		if _, err := r.FindByID(ctx, item.ID); err == nil {
			return nil, kratoserrors.Conflict("VERSION_CONFLICT", "wiki_page version conflict")
		} else if !errors.Is(err, domain.ErrWikiPageNotFound) {
			return nil, err
		}
		return nil, domain.ErrWikiPageNotFound
	}
	return r.FindByID(ctx, item.ID)
}

func (r *wikiPageRepo) DeleteWikiPage(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).SoftDeleteWikiPage(ctx, db.SoftDeleteWikiPageParams{
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        id.String(),
	})
	if err != nil {
		if r.data.dialect == "postgres" {
			return resourceWriteError(err, true, domain.ErrWikiPageInvalidArgument)
		}
		return err
	}
	if affected == 0 {
		return domain.ErrWikiPageNotFound
	}
	return nil
}
