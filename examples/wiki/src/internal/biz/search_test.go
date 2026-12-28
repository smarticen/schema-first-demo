package biz

import (
	"context"
	"testing"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

type searchRepo struct {
	gen.WikiPageRepo
	scope string
}

func (repo *searchRepo) ListWikiPages(ctx context.Context, opts ...gen.ListOption) ([]*gen.WikiPage, error) {
	var options gen.ListOptions
	for _, option := range opts {
		option(&options)
	}
	repo.scope = options.ScopeValue
	return []*gen.WikiPage{{Title: "other"}, {Title: "one", MarkdownBody: "Needle"}, {Title: "needle"}}, nil
}
func TestScopedSearch(t *testing.T) {
	repo := &searchRepo{}
	usecase := &Workspace{pages: gen.NewWikiPageUsecase(repo, gen.NewEventBus(), nil)}
	space := uuid.NewString()
	hits, err := usecase.queryPages(t.Context(), space, "needle", 1)
	if err != nil || len(hits) != 1 || hits[0].Title != "one" || repo.scope != space {
		t.Fatalf("hits=%v scope=%q err=%v", hits, repo.scope, err)
	}
	if _, err := usecase.queryPages(t.Context(), "", "needle", 1); err == nil {
		t.Fatal("expected missing space error")
	}
}
