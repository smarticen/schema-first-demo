package biz

import (
	"context"

	"example.com/wiki/internal/domain"
)

func (work *Workspace) BeforeCreateWikiPage(ctx context.Context, item *domain.WikiPage) error {
	return work.CitePage(ctx, item)
}

func (work *Workspace) BeforeUpdateWikiPage(ctx context.Context, item *domain.WikiPage) error {
	return work.CitePage(ctx, item)
}
