package service

import (
	"context"
	"errors"
	"testing"

	article "example.com/demo/api/article/v1"
	"example.com/demo/internal/biz"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type rejectUpdate struct{ err error }

func (r rejectUpdate) AfterUpdateArticle(context.Context, *biz.Article) error {
	return r.err
}

func TestAfterUpdateRollback(t *testing.T) {
	ctx := t.Context()
	svc := newTestArticleService()
	failure := errors.New("after update")
	svc.app = rejectUpdate{failure}
	created, err := svc.CreateArticle(ctx, &article.CreateArticleRequest{Article: &article.Article{Title: "published"}})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := svc.UpdateArticle(ctx, &article.UpdateArticleRequest{
		Article:    &article.Article{Id: created.Id, Title: "draft"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	})
	if reply != nil || !errors.Is(err, failure) {
		t.Fatal(reply, err)
	}
	stored, err := svc.GetArticle(ctx, &article.GetArticleRequest{Id: created.Id})
	if err != nil || stored.Title != created.Title {
		t.Fatal(stored, err)
	}
}
