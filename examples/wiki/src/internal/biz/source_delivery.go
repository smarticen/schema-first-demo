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
	if err = work.AfterGetSource(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (work *Workspace) AfterGetSource(ctx context.Context, item *gen.Source) error {
	if item == nil {
		return gen.ErrSourceNotFound
	}
	if err := work.check(ctx, item.SpaceId); err != nil {
		return err
	}
	return work.checkSourceAccess(ctx, item.SpaceId, item.ID.String())
}

// Set the generated SQL scope only on this external read. It runs before
// filtering, ordering and pagination. Internal import, retry and withdrawal
// still need the complete set, including suspended identities.
func (work *Workspace) BeforeListSources(ctx context.Context, opts *gen.ListOptions) (context.Context, error) {
	if opts == nil || opts.ScopeField != "space_id" || opts.ScopeValue == "" {
		return nil, gen.ErrSourceInvalidArgument
	}
	if err := work.check(ctx, opts.ScopeValue); err != nil {
		return nil, err
	}
	return gen.WithVisibleSources(ctx, opts.ScopeValue), nil
}
