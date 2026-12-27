package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	article "example.com/demo/api/article/v1"
	"example.com/demo/internal/biz"
	"example.com/demo/internal/data"
	"example.com/demo/internal/service"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func TestArticleUpdateMask(t *testing.T) {
	ctx := t.Context()
	store, _ := articleStore(t)
	svc := service.NewArticleService(biz.NewArticleUsecase(data.NewArticleRepo(store)))
	created, err := svc.CreateArticle(ctx, &article.CreateArticleRequest{Article: &article.Article{Title: "old", AuthorId: "editor", Amount: 23, Published: true}})
	if err != nil {
		t.Fatal(err)
	}
	update := func(in *article.Article, paths ...string) (*article.Article, error) {
		in.Id = created.Id
		return svc.UpdateArticle(ctx, &article.UpdateArticleRequest{Article: in, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}})
	}
	for _, paths := range [][]string{nil, {""}, {"missing"}, {"title.nested"}, {"publish_at.missing"}, {"id"}, {"status"}, {"created_at"}, {"updated_at"}, {"amount"}, {"author_id"}, {"title", "missing"}, {"*", "title"}} {
		in := &article.Article{Title: "invalid", AuthorId: "other", Amount: 42}
		if _, err := update(in, paths...); !kerrors.IsBadRequest(err) {
			t.Fatalf("expected invalid argument for mask %q: %v", paths, err)
		}
	}
	// An AIP immutable field may be sent unchanged. Server-owned fields
	// must be ignored even when this leaves no mutable mask paths.
	for _, paths := range [][]string{{"quota"}, {"author_id"}, {"quota", "author_id"}} {
		got, err := update(&article.Article{Title: "unmasked", Quota: 99, AuthorId: "editor"}, paths...)
		if err != nil || !proto.Equal(got, created) {
			t.Fatalf("no-op mask %q: %v %v", paths, got, err)
		}
	}
	edited, err := update(&article.Article{Title: "new", Quota: 99, AuthorId: "editor"}, "quota", "title", "author_id")
	if err != nil || edited.Title != "new" || edited.Quota != 0 || !edited.Published || edited.AuthorId != "editor" {
		t.Fatalf("mixed mask: %v %v", edited, err)
	}
	replaced, err := update(&article.Article{Title: "final", Quota: 99}, "*")
	if err != nil || replaced.Title != "final" || replaced.Published || replaced.Amount != 23 || replaced.AuthorId != "editor" || replaced.Quota != 0 {
		t.Fatalf("wildcard: %v %v", replaced, err)
	}
}

// Pause one update after it has read the original article. The second either
// enters the same SQLite transaction boundary or completes without it. In
// the latter case the first write would restore the old view count.
type interleavedArticles struct {
	biz.ArticleRepo
	firstReady, secondStarted, resume chan struct{}
}
type editKey struct{}

func (r *interleavedArticles) InTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(editKey{}) == "views" {
		close(r.secondStarted)
	}
	return r.ArticleRepo.(biz.Transaction).InTx(ctx, fn)
}

var errAbort = errors.New("abort after update")

func (r *interleavedArticles) UpdateArticle(ctx context.Context, in *biz.Article) (*biz.Article, error) {
	if ctx.Value(editKey{}) == "title" {
		close(r.firstReady)
		select {
		case <-r.resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	got, err := r.ArticleRepo.UpdateArticle(ctx, in)
	if err == nil && ctx.Value(editKey{}) == "abort" {
		return nil, errAbort
	}
	return got, err
}

func TestConcurrentArticleUpdates(t *testing.T) {
	store, _ := articleStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	repo := &interleavedArticles{ArticleRepo: data.NewArticleRepo(store), firstReady: make(chan struct{}), secondStarted: make(chan struct{}), resume: make(chan struct{})}
	svc := service.NewArticleService(biz.NewArticleUsecase(repo))
	created, err := svc.CreateArticle(ctx, &article.CreateArticleRequest{Article: &article.Article{Title: "old"}})
	if err != nil {
		t.Fatal(err)
	}
	update := func(tag, path string, in *article.Article) error {
		in.Id = created.Id
		_, err := svc.UpdateArticle(context.WithValue(ctx, editKey{}, tag), &article.UpdateArticleRequest{Article: in, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{path}}})
		return err
	}
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- update("title", "title", &article.Article{Title: "new"}) }()
	select {
	case <-repo.firstReady:
	case err := <-first:
		t.Fatalf("first request stopped early: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() { second <- update("views", "views", &article.Article{Views: 42}) }()
	select {
	case <-repo.secondStarted:
		close(repo.resume)
		err = <-second
	case err = <-second:
		close(repo.resume)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if firstErr := <-first; firstErr != nil || err != nil {
		t.Fatalf("concurrent edits: %v %v", firstErr, err)
	}
	get := func() *article.Article {
		t.Helper()
		got, err := svc.GetArticle(ctx, &article.GetArticleRequest{Id: created.Id})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := get()
	if got.Title != "new" || got.Views != 42 {
		t.Fatalf("lost update: %v", got)
	}
	if err := update("abort", "title", &article.Article{Title: "rolled back"}); !errors.Is(err, errAbort) {
		t.Fatalf("abort returned %v", err)
	}
	if !proto.Equal(got, get()) {
		t.Fatal("failed update committed")
	}
}
