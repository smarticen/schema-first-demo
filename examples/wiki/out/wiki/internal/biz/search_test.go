package biz

import (
	"context"
	"github.com/google/uuid"
	"testing"
)

type searchRepo struct {
	WikiPageRepo
	scope string
}

func (repo *searchRepo) ListWikiPages(ctx context.Context, opts ...ListOption) ([]*WikiPage, error) {
	var options ListOptions
	for _, option := range opts {
		option(&options)
	}
	repo.scope = options.ScopeValue
	return []*WikiPage{{Title: "other"}, {Title: "one", MarkdownBody: "Needle"}, {Title: "needle"}}, nil
}
func TestScopedSearch(t *testing.T) {
	repo := &searchRepo{}
	usecase := &RetrievalUsecase{wiki_page: &WikiPageUsecase{repo: repo}}
	space := uuid.NewString()
	hits, err := usecase.SearchKnowledge(t.Context(), space, "needle", 1)
	if err != nil || len(hits) != 1 || hits[0].Title != "one" || repo.scope != space {
		t.Fatalf("hits=%v scope=%q err=%v", hits, repo.scope, err)
	}
	if _, err := usecase.SearchKnowledge(t.Context(), "", "needle", 1); err == nil {
		t.Fatal("expected missing space error")
	}
}
