package service

import (
	"context"
	"maps"
	"testing"
	"time"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeMetaSchemaRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.MetaSchema
}

func newTestMetaSchemaService() *MetaSchemaService {
	return NewMetaSchemaService(domain.NewMetaSchemaUsecase(&fakeMetaSchemaRepo{items: map[uuid.UUID]*domain.MetaSchema{}}), nil)
}

func (r *fakeMetaSchemaRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	order, items := r.order, maps.Clone(r.items)
	if err := fn(ctx); err != nil {
		r.order, r.items = order, items
		return err
	}
	return nil
}

func (r *fakeMetaSchemaRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.MetaSchema, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrMetaSchemaNotFound
	}
	c := *item
	return &c, nil
}

func (r *fakeMetaSchemaRepo) ListMetaSchemas(_ context.Context, opts ...aipquery.ListOption) ([]*domain.MetaSchema, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	out := make([]*domain.MetaSchema, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			c := *item
			out = append(out, &c)
		}
	}
	if options.Offset >= len(out) {
		return []*domain.MetaSchema{}, nil
	}
	end := min(options.Offset+options.Limit, len(out))
	return out[options.Offset:end], nil
}

func (r *fakeMetaSchemaRepo) CreateMetaSchema(_ context.Context, in *domain.MetaSchema) (*domain.MetaSchema, error) {
	now := time.Now()
	c := *in
	c.ID = uuid.Must(uuid.NewV7())
	if c.Version == 0 {
		c.Version = 1
	}
	c.Status = domain.MetaSchemaStatusActive
	c.CreatedAt = now
	c.UpdatedAt = now
	r.order = append(r.order, c.ID)
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeMetaSchemaRepo) UpdateMetaSchema(_ context.Context, in *domain.MetaSchema) (*domain.MetaSchema, error) {
	cur, ok := r.items[in.ID]
	if !ok {
		return nil, domain.ErrMetaSchemaNotFound
	}
	if cur.Version != in.Version {
		return nil, kratoserrors.Conflict("VERSION_CONFLICT", "meta_schema version conflict")
	}
	c := *in
	c.Version = cur.Version + 1
	c.Status = cur.Status
	c.CreatedAt = cur.CreatedAt
	c.UpdatedAt = time.Now()
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeMetaSchemaRepo) DeleteMetaSchema(_ context.Context, id uuid.UUID) error {
	if _, ok := r.items[id]; !ok {
		return domain.ErrMetaSchemaNotFound
	}
	delete(r.items, id)
	return nil
}

func TestMetaSchemaServiceCRUD(t *testing.T) {
	ctx := context.Background()
	svc := newTestMetaSchemaService()
	created, err := svc.CreateMetaSchema(ctx, &metaschemav1.CreateMetaSchemaRequest{MetaSchema: &metaschemav1.MetaSchema{}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if _, err := svc.GetMetaSchema(ctx, &metaschemav1.GetMetaSchemaRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if _, err := svc.UpdateMetaSchema(ctx, &metaschemav1.UpdateMetaSchemaRequest{
		MetaSchema: &metaschemav1.MetaSchema{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if _, err := svc.DeleteMetaSchema(ctx, &metaschemav1.DeleteMetaSchemaRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetMetaSchema(ctx, &metaschemav1.GetMetaSchemaRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
