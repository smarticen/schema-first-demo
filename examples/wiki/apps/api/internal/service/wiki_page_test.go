package service

import (
	"context"
	"maps"
	"testing"
	"time"

	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type fakeWikiPageRepo struct {
	order []uuid.UUID
	items map[uuid.UUID]*domain.WikiPage
}

func newTestWikiService() *WikiService {
	return NewWikiService(domain.NewWikiPageUsecase(&fakeWikiPageRepo{items: map[uuid.UUID]*domain.WikiPage{}}), nil)
}

func (r *fakeWikiPageRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	order, items := r.order, maps.Clone(r.items)
	if err := fn(ctx); err != nil {
		r.order, r.items = order, items
		return err
	}
	return nil
}

func (r *fakeWikiPageRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.WikiPage, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, domain.ErrWikiPageNotFound
	}
	c := *item
	return &c, nil
}

func (r *fakeWikiPageRepo) ListWikiPages(_ context.Context, opts ...aipquery.ListOption) ([]*domain.WikiPage, error) {
	options := aipquery.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	out := make([]*domain.WikiPage, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			c := *item
			out = append(out, &c)
		}
	}
	if options.Offset >= len(out) {
		return []*domain.WikiPage{}, nil
	}
	end := min(options.Offset+options.Limit, len(out))
	return out[options.Offset:end], nil
}

func (r *fakeWikiPageRepo) CreateWikiPage(_ context.Context, in *domain.WikiPage) (*domain.WikiPage, error) {
	now := time.Now()
	c := *in
	c.ID = uuid.Must(uuid.NewV7())
	if c.Version == 0 {
		c.Version = 1
	}
	c.Status = domain.WikiPageStatusActive
	c.CreatedAt = now
	c.UpdatedAt = now
	r.order = append(r.order, c.ID)
	r.items[c.ID] = &c
	out := c
	return &out, nil
}

func (r *fakeWikiPageRepo) UpdateWikiPage(_ context.Context, in *domain.WikiPage) (*domain.WikiPage, error) {
	cur, ok := r.items[in.ID]
	if !ok {
		return nil, domain.ErrWikiPageNotFound
	}
	if cur.Version != in.Version {
		return nil, kratoserrors.Conflict("VERSION_CONFLICT", "wiki_page version conflict")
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

func (r *fakeWikiPageRepo) DeleteWikiPage(_ context.Context, id uuid.UUID) error {
	if _, ok := r.items[id]; !ok {
		return domain.ErrWikiPageNotFound
	}
	delete(r.items, id)
	return nil
}

func TestWikiServiceCRUD(t *testing.T) {
	ctx := context.Background()
	svc := newTestWikiService()
	created, err := svc.CreateWikiPage(ctx, &wikipagev1.CreateWikiPageRequest{WikiPage: &wikipagev1.WikiPage{}})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if _, err := svc.GetWikiPage(ctx, &wikipagev1.GetWikiPageRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if _, err := svc.UpdateWikiPage(ctx, &wikipagev1.UpdateWikiPageRequest{
		WikiPage:   &wikipagev1.WikiPage{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	}); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if _, err := svc.DeleteWikiPage(ctx, &wikipagev1.DeleteWikiPageRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if _, err := svc.GetWikiPage(ctx, &wikipagev1.GetWikiPageRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
}
