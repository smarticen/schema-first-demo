package service

import (
	"context"
	"maps"
	"testing"
	"time"

	spacev1 "example.com/wiki/api/space/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeSpaceRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.Space
}

func newTestSpaceService() *SpaceService {
	return NewSpaceService(domain.NewSpaceUsecase(&fakeSpaceRepo{items: map[uuid.UUID]*domain.Space{}}), nil)
}

func (r *fakeSpaceRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	order, items := r.order, maps.Clone(r.items)
	if err := fn(ctx); err != nil {
		r.order, r.items = order, items
		return err
	}
	return nil
}

func (r *fakeSpaceRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Space, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrSpaceNotFound
	}
	c := *item
	return &c, nil
}

func (r *fakeSpaceRepo) ListSpaces(_ context.Context, opts ...aipquery.ListOption) ([]*domain.Space, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	out := make([]*domain.Space, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			c := *item
			out = append(out, &c)
		}
	}
	if options.Offset >= len(out) {
		return []*domain.Space{}, nil
	}
	end := min(options.Offset+options.Limit, len(out))
	return out[options.Offset:end], nil
}

func (r *fakeSpaceRepo) CreateSpace(_ context.Context, in *domain.Space) (*domain.Space, error) {
	now := time.Now()
	c := *in
	c.ID = uuid.Must(uuid.NewV7())
	if c.Version == 0 {
		c.Version = 1
	}
	c.Status = domain.SpaceStatusActive
	c.CreatedAt = now
	c.UpdatedAt = now
	r.order = append(r.order, c.ID)
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeSpaceRepo) UpdateSpace(_ context.Context, in *domain.Space) (*domain.Space, error) {
	cur, ok := r.items[in.ID]
	if !ok {
		return nil, domain.ErrSpaceNotFound
	}
	if cur.Version != in.Version {
		return nil, kratoserrors.Conflict("VERSION_CONFLICT", "space version conflict")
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

func (r *fakeSpaceRepo) DeleteSpace(_ context.Context, id uuid.UUID) error {
	if _, ok := r.items[id]; !ok {
		return domain.ErrSpaceNotFound
	}
	delete(r.items, id)
	return nil
}

func TestSpaceServiceCRUD(t *testing.T) {
	ctx := context.Background()
	svc := newTestSpaceService()
	created, err := svc.CreateSpace(ctx, &spacev1.CreateSpaceRequest{Space: &spacev1.Space{}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if _, err := svc.GetSpace(ctx, &spacev1.GetSpaceRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if _, err := svc.UpdateSpace(ctx, &spacev1.UpdateSpaceRequest{
		Space:      &spacev1.Space{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if _, err := svc.DeleteSpace(ctx, &spacev1.DeleteSpaceRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetSpace(ctx, &spacev1.GetSpaceRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
