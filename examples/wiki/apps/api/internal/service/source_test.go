package service

import (
	"context"
	"maps"
	"testing"
	"time"

	sourcev1 "example.com/wiki/api/source/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeSourceRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.Source
}

func newTestSourceService() *SourceService {
	return NewSourceService(domain.NewSourceUsecase(&fakeSourceRepo{items: map[uuid.UUID]*domain.Source{}}), nil)
}

func (r *fakeSourceRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	order, items := r.order, maps.Clone(r.items)
	if err := fn(ctx); err != nil {
		r.order, r.items = order, items
		return err
	}
	return nil
}

func (r *fakeSourceRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Source, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrSourceNotFound
	}
	c := *item
	return &c, nil
}

func (r *fakeSourceRepo) ListSources(_ context.Context, opts ...aipquery.ListOption) ([]*domain.Source, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	out := make([]*domain.Source, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			c := *item
			out = append(out, &c)
		}
	}
	if options.Offset >= len(out) {
		return []*domain.Source{}, nil
	}
	end := min(options.Offset+options.Limit, len(out))
	return out[options.Offset:end], nil
}

func (r *fakeSourceRepo) CreateSource(_ context.Context, in *domain.Source) (*domain.Source, error) {
	now := time.Now()
	c := *in
	c.ID = uuid.Must(uuid.NewV7())
	c.Status = domain.SourceStatusActive
	c.CreatedAt = now
	c.UpdatedAt = now
	r.order = append(r.order, c.ID)
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeSourceRepo) UpdateSource(_ context.Context, in *domain.Source) (*domain.Source, error) {
	cur, ok := r.items[in.ID]
	if !ok {
		return nil, domain.ErrSourceNotFound
	}
	c := *in
	c.Status = cur.Status
	c.CreatedAt = cur.CreatedAt
	c.UpdatedAt = time.Now()
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeSourceRepo) DeleteSource(_ context.Context, id uuid.UUID) error {
	if _, ok := r.items[id]; !ok {
		return domain.ErrSourceNotFound
	}
	delete(r.items, id)
	return nil
}

func TestSourceServiceCRUD(t *testing.T) {
	ctx := context.Background()
	svc := newTestSourceService()
	created, err := svc.CreateSource(ctx, &sourcev1.CreateSourceRequest{Source: &sourcev1.Source{}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if _, err := svc.GetSource(ctx, &sourcev1.GetSourceRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if _, err := svc.UpdateSource(ctx, &sourcev1.UpdateSourceRequest{
		Source:     &sourcev1.Source{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if _, err := svc.DeleteSource(ctx, &sourcev1.DeleteSourceRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetSource(ctx, &sourcev1.GetSourceRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
