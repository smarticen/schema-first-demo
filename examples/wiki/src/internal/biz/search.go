package biz

import (
	"context"
	"strings"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

func (work *Workspace) queryPages(ctx context.Context, spaceID, query string, limit int) ([]*gen.WikiPage, error) {
	space, err := uuid.Parse(spaceID)
	query = strings.ToLower(strings.TrimSpace(query))
	if err != nil || space == uuid.Nil || query == "" || limit < 0 || limit > 100 {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	if limit == 0 {
		limit = 10
	}
	return work.searchPages(ctx, space.String(), query, limit)
}

func (work *Workspace) searchPages(ctx context.Context, spaceID, query string, limit int) ([]*gen.WikiPage, error) {
	const batch = 100
	var matches []*gen.WikiPage
	for offset := 0; ; offset += batch {
		pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", spaceID), gen.ListLimit(batch), gen.ListOffset(offset))
		if err != nil {
			return nil, err
		}
		for _, page := range pages {
			if strings.Contains(strings.ToLower(page.PageKey+"\n"+page.Title+"\n"+page.Summary+"\n"+page.MarkdownBody), query) {
				matches = append(matches, page)
				if len(matches) == limit {
					return matches, nil
				}
			}
		}
		if len(pages) < batch {
			return matches, nil
		}
	}
}
