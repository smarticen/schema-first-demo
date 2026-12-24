package biz

import (
	"context"
	"github.com/google/uuid"
	"strings"
)

func (uc *RetrievalUsecase) SearchKnowledge(ctx context.Context, spaceID, query string, limit int) ([]*WikiPage, error) {
	space, err := uuid.Parse(spaceID)
	query = strings.ToLower(strings.TrimSpace(query))
	if err != nil || space == uuid.Nil || query == "" || limit < 0 || limit > 100 {
		return nil, ErrWikiPageInvalidArgument
	}
	if limit == 0 {
		limit = 10
	}
	return uc.searchPages(ctx, space.String(), query, limit)
}

func (uc *RetrievalUsecase) searchPages(ctx context.Context, spaceID, query string, limit int) ([]*WikiPage, error) {
	const batch = 100
	var matches []*WikiPage
	for offset := 0; ; offset += batch {
		pages, err := uc.wiki_page.ListWikiPages(ctx, ListScope("space_id", spaceID), ListLimit(batch), ListOffset(offset))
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
