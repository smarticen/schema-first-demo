package biz

import (
	"context"

	gen "example.com/wiki/internal/biz"
)

func (work *Workspace) BeforeCreateWikiPage(ctx context.Context, item *gen.WikiPage) error {
	return work.CitePage(ctx, item)
}

func (work *Workspace) BeforeUpdateWikiPage(ctx context.Context, item *gen.WikiPage) error {
	return work.CitePage(ctx, item)
}
