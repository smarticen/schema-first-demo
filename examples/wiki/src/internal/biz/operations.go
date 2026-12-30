package biz

import (
	"context"

	gen "example.com/wiki/internal/biz"
)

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
