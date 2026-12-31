package data

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/todo/internal/aipquery"
	"example.com/todo/internal/data/db"
	"example.com/todo/internal/domain"
	"github.com/google/uuid"
)

// The INSERT and both SELECTs share one projection. Its sqlc parameter type
// has a stable name even when sqlc inflects the table name differently or
// infers a dedicated GetTodoByIDRow for a subset of columns.
type todoRow db.CreateTodoParams

func toBizTodo(po todoRow) (*domain.Todo, error) {
	id, err := uuid.Parse(po.ID)
	if err != nil {
		return nil, err
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, po.CreatedAt)
	updatedAt, _ := time.Parse(time.RFC3339Nano, po.UpdatedAt)
	return &domain.Todo{
		ID:        id,
		Title:     po.Title,
		Content:   po.Content,
		Completed: po.Completed != 0,
		Status:    domain.TodoStatus(po.Status),
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}, nil
}

var todoAIPColumns = map[string]aipquery.Column{
	"id":         {Column: "\"id\"", Kind: aipquery.ColString},
	"title":      {Column: "\"title\"", Kind: aipquery.ColString},
	"content":    {Column: "\"content\"", Kind: aipquery.ColString, FilterOnly: true},
	"completed":  {Column: "\"completed\"", Kind: aipquery.ColBool, FilterOnly: true},
	"created_at": {Column: "\"created_at\"", Kind: aipquery.ColTimestamp},
	"updated_at": {Column: "\"updated_at\"", Kind: aipquery.ColTimestamp},
}

type todoRepo struct {
	data *Data
}

// NewTodoRepo creates a TodoRepo backed by sqlc and parameterized AIP SQL.
func NewTodoRepo(data *Data) domain.TodoRepo {
	return &todoRepo{data: data}
}

// InTx binds repository queries and application hooks to the same transaction.
func (r *todoRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.data.InTx(ctx, fn)
}

func (r *todoRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Todo, error) {
	po, err := r.data.Q(ctx).GetTodoByID(ctx, id.String())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrTodoNotFound
		}
		return nil, err
	}
	return toBizTodo(todoRow{
		ID:        po.ID,
		Title:     po.Title,
		Content:   po.Content,
		Completed: po.Completed,
		Status:    po.Status,
		CreatedAt: po.CreatedAt,
		UpdatedAt: po.UpdatedAt,
	})
}

func (r *todoRepo) ListTodos(ctx context.Context, opts ...aipquery.ListOption) ([]*domain.Todo, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, domain.ErrTodoInvalidArgument
	}
	var baseWhere []string
	var baseArgs []any
	baseWhere = append(baseWhere, "status = 1")
	query, args, err := aipquery.BuildListSQL(
		r.data.dialect,
		"\"todos\"",
		[]string{"\"id\"", "\"title\"", "\"content\"", "\"completed\"", "\"status\"", "\"created_at\"", "\"updated_at\""},
		baseWhere,
		baseArgs,
		todoAIPColumns,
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

	items := make([]*domain.Todo, 0)
	for rows.Next() {
		var po todoRow
		if err := rows.Scan(&po.ID, &po.Title, &po.Content, &po.Completed, &po.Status, &po.CreatedAt, &po.UpdatedAt); err != nil {
			return nil, err
		}
		item, err := toBizTodo(po)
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

func (r *todoRepo) CreateTodo(ctx context.Context, item *domain.Todo) (*domain.Todo, error) {
	now := time.Now().UTC()
	id := uuid.Must(uuid.NewV7())
	ts := now.Format(time.RFC3339Nano)
	var completedDB int64
	if item.Completed {
		completedDB = 1
	}
	err := r.data.Q(ctx).CreateTodo(ctx, db.CreateTodoParams{
		ID:        id.String(),
		Title:     item.Title,
		Content:   item.Content,
		Completed: completedDB,
		Status:    int64(domain.TodoStatusActive),
		CreatedAt: ts,
		UpdatedAt: ts,
	})
	if err != nil {
		return nil, err
	}
	return &domain.Todo{
		ID:        id,
		Title:     item.Title,
		Content:   item.Content,
		Completed: item.Completed,
		Status:    domain.TodoStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (r *todoRepo) UpdateTodo(ctx context.Context, item *domain.Todo) (*domain.Todo, error) {
	now := time.Now().UTC()
	var completedDB int64
	if item.Completed {
		completedDB = 1
	}
	affected, err := r.data.Q(ctx).UpdateTodo(ctx, db.UpdateTodoParams{
		Title:     item.Title,
		Content:   item.Content,
		Completed: completedDB,
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        item.ID.String(),
	})
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, domain.ErrTodoNotFound
	}
	return r.FindByID(ctx, item.ID)
}

func (r *todoRepo) DeleteTodo(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	affected, err := r.data.Q(ctx).SoftDeleteTodo(ctx, db.SoftDeleteTodoParams{
		UpdatedAt: now.Format(time.RFC3339Nano),
		ID:        id.String(),
	})
	if err != nil {

		return err
	}
	if affected == 0 {
		return domain.ErrTodoNotFound
	}
	return nil
}
