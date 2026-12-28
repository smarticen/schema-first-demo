package biz

import (
	"context"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

func (work *Workspace) DeleteMetaSchema(ctx context.Context, id uuid.UUID) error {
	if err := work.Guard(ctx, id.String()); err != nil {
		return err
	}
	return work.schemas.DeleteMetaSchema(ctx, id)
}
func (work *Workspace) DeleteSource(ctx context.Context, id uuid.UUID) error {
	if err := work.CheckSourceRemoval(ctx, id.String()); err != nil {
		return err
	}
	return work.sources.DeleteSource(ctx, id)
}
func (work *Workspace) CreateWikiPage(ctx context.Context, item *gen.WikiPage) (*gen.WikiPage, error) {
	if err := work.CitePage(ctx, item); err != nil {
		return nil, err
	}
	return work.pages.CreateWikiPage(ctx, item)
}
func (work *Workspace) UpdateWikiPage(ctx context.Context, item *gen.WikiPage) (*gen.WikiPage, error) {
	if err := work.CitePage(ctx, item); err != nil {
		return nil, err
	}
	return work.pages.UpdateWikiPage(ctx, item)
}
