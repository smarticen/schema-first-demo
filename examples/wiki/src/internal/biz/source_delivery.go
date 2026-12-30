package biz

import (
	"context"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

// Identity is retained during an access review. Metadata such as the original
// title, remote path and last successful cursor require the same grant as the
// original itself.
func (work *Workspace) checkSourceAccess(ctx context.Context, space, id string) error {
	var suspended bool
	if err := work.store.One(ctx, gen.QueryAccessSuspended, space, id).Scan(&suspended); err != nil {
		return err
	}
	if suspended {
		return gen.ErrSourceNotFound
	}
	return nil
}

func (work *Workspace) sourceForRead(ctx context.Context, id uuid.UUID) (*gen.Source, error) {
	item, err := work.sources.GetSource(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = work.check(ctx, item.SpaceId); err != nil {
		return nil, err
	}
	if err = work.checkSourceAccess(ctx, item.SpaceId, item.ID.String()); err != nil {
		return nil, err
	}
	return item, nil
}

func (work *Workspace) GetSource(ctx context.Context, id uuid.UUID) (*gen.Source, error) {
	var item *gen.Source
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		item, err = work.sourceForRead(ctx, id)
		return err
	})
	return item, err
}

// Set the generated SQL scope only on this external read. It runs before
// filtering, ordering and pagination. Internal import, retry and withdrawal
// still need the complete set, including suspended identities.
func (work *Workspace) ListSources(ctx context.Context, opts ...gen.ListOption) ([]*gen.Source, error) {
	var options gen.ListOptions
	for _, option := range opts {
		option(&options)
	}
	if options.ScopeField != "space_id" || options.ScopeValue == "" {
		return nil, gen.ErrSourceInvalidArgument
	}
	var items []*gen.Source
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.check(ctx, options.ScopeValue); err != nil {
			return err
		}
		var err error
		items, err = work.sources.ListSources(gen.WithVisibleSources(ctx, options.ScopeValue), opts...)
		return err
	})
	return items, err
}
