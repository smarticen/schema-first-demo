package biz

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"
)

// Identity is retained during an access review. Metadata such as the original
// title, remote path and last successful cursor require the same grant as the
// original itself.
func (work *Workspace) checkSourceAccess(ctx context.Context, space, id string) error {
	suspended, err := ops.SpaceID(space).AccessSuspended(ctx, work.store.Q(ctx), id)
	if err == nil && suspended {
		return domain.ErrSourceNotFound
	}
	return err
}

func (work *Workspace) sourceForRead(ctx context.Context, id uuid.UUID) (*domain.Source, error) {
	item, err := work.sources.GetSource(ctx, id)
	if err != nil {
		return nil, err
	}
	return discardOnError(item, work.AfterGetSource(ctx, item))
}

func (work *Workspace) AfterGetSource(ctx context.Context, item *domain.Source) error {
	if item == nil {
		return domain.ErrSourceNotFound
	}
	if err := work.check(ctx, item.SpaceId); err != nil {
		return err
	}
	return work.checkSourceAccess(ctx, item.SpaceId, item.ID.String())
}

// Set the generated SQL scope only on this external read. It runs before
// filtering, ordering and pagination. Internal import, retry and withdrawal
// still need the complete set, including suspended identities.
func (work *Workspace) BeforeListSources(ctx context.Context, opts *aipquery.ListOptions) (context.Context, error) {
	if opts == nil || opts.ScopeField != "space_id" || opts.ScopeValue == "" {
		return nil, domain.ErrSourceInvalidArgument
	}
	if err := work.check(ctx, opts.ScopeValue); err != nil {
		return nil, err
	}
	return domain.WithVisibleSources(ctx, opts.ScopeValue), nil
}
