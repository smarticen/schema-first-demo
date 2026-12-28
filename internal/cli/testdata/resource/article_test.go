package integration

import (
	"context"
	"database/sql"
	"log/slog"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	article "example.com/demo/api/article/v1"
	"example.com/demo/internal/biz"
	"example.com/demo/internal/conf"
	"example.com/demo/internal/data"
	"example.com/demo/internal/server"
	"example.com/demo/internal/service"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func articleStore(t *testing.T) (*data.Data, *sql.DB) {
	t.Helper()
	ctx := t.Context()
	source := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	snapshot, err := os.ReadFile("../internal/data/sql/snapshot/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, string(snapshot)); err != nil {
		t.Fatal(err)
	}
	store, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{Driver: "sqlite", Source: source}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return store, db
}

func TestArticleHTTPPersistence(t *testing.T) {
	ctx := t.Context()
	store, db := articleStore(t)
	opts := server.NewServerOptions(slog.Default())
	opts.Auth = func(context.Context, transport.Header) (server.AuthPrincipal, error) {
		return server.AuthPrincipal{ID: "editor", Permissions: []string{"article:read", "article:write"}}, nil
	}
	articles := service.NewArticleService(biz.NewArticleUsecase(data.NewArticleRepo(store)))
	items := service.NewItemService(biz.NewItemUsecase(data.NewItemRepo(store)))
	reg := server.NewRegistrar(opts, articles, items)
	validator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.NewHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, reg, validator))
	defer srv.Close()
	conn, err := khttp.NewClient(ctx, khttp.WithEndpoint(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := article.NewArticleServiceHTTPClient(conn)
	input := &article.Article{
		Title: "It's Friday", Published: true, Priority: -12, Views: 1<<54 + 1,
		AuthorId: "editor", Quota: 99,
		PublishAt: timestamppb.New(time.Unix(1718150400, 123456789)),
	}
	created, err := client.CreateArticle(ctx, &article.CreateArticleRequest{Article: input})
	if err != nil {
		t.Fatal(err)
	}
	if created.Quota != 0 || created.AuthorId != input.AuthorId {
		t.Fatalf("server-owned fields or immutable author: %v", created)
	}
	key := &article.GetArticleRequest{Id: created.Id}
	got, err := client.GetArticle(ctx, key)
	if err != nil || got.Title != input.Title || !got.Published || got.Priority != input.Priority || got.Views != input.Views || !proto.Equal(got.PublishAt, input.PublishAt) || got.Status != article.ArticleStatus_ARTICLE_STATUS_ACTIVE {
		t.Fatalf("read after create: %v, %v", got, err)
	}
	page, err := client.ListArticles(ctx, &article.ListArticlesRequest{Filter: "priority < 0", OrderBy: "views desc"})
	if err != nil || len(page.GetArticles()) != 1 || page.GetArticles()[0].Id != key.Id {
		t.Fatalf("list: %v %v", page, err)
	}

	updated, err := client.UpdateArticle(ctx, &article.UpdateArticleRequest{
		Article:    &article.Article{Id: created.Id, Title: "edited", Published: false},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title", "published"}},
	})
	if err != nil || updated.Title != "edited" || updated.Published || updated.Priority != input.Priority || updated.Views != input.Views || !proto.Equal(updated.PublishAt, input.PublishAt) {
		t.Fatalf("masked update: %v %v", updated, err)
	}
	fresh, err := client.GetArticle(ctx, key)
	if err != nil || !proto.Equal(fresh, updated) {
		t.Fatalf("stale read: %v %v", fresh, err)
	}
	if _, err := client.DeleteArticle(ctx, &article.DeleteArticleRequest{Id: created.Id}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetArticle(ctx, key); !kerrors.IsNotFound(err) {
		t.Fatalf("deleted row still visible: %v", err)
	}
	var status int
	if err := db.QueryRowContext(ctx, "SELECT status FROM articles WHERE id=?", key.Id).Scan(&status); err != nil || status != 2 {
		t.Fatalf("soft delete: %d %v", status, err)
	}
}

func TestArticleTimestampPresence(t *testing.T) {
	ctx := t.Context()
	store, db := articleStore(t)
	svc := service.NewArticleService(biz.NewArticleUsecase(data.NewArticleRepo(store)))
	created, err := svc.CreateArticle(ctx, &article.CreateArticleRequest{Article: &article.Article{
		Title: "draft", Amount: math.MaxUint64,
	}})
	if err != nil || created.GetPublishAt() != nil {
		t.Fatalf("absent timestamp on create: %v, %v", created, err)
	}
	check := func(stamp *timestamppb.Timestamp, text string) {
		t.Helper()
		got, err := svc.GetArticle(ctx, &article.GetArticleRequest{Id: created.Id})
		if err != nil || !proto.Equal(got.GetPublishAt(), stamp) || got.GetAmount() != math.MaxUint64 {
			t.Fatalf("read timestamp %q or uint64: %v, %v", text, got, err)
		}
		var stored string
		if err := db.QueryRowContext(ctx, "SELECT publish_at FROM articles WHERE id=?", created.Id).Scan(&stored); err != nil || stored != text {
			t.Fatalf("stored timestamp %q, want %q: %v", stored, text, err)
		}
	}
	check(nil, "")
	for _, text := range []string{"0001-01-01T00:00:00Z", "1970-01-01T00:00:00Z", "2026-12-26T01:02:03.123456789Z", ""} {
		var stamp *timestamppb.Timestamp
		if text != "" {
			value, err := time.Parse(time.RFC3339Nano, text)
			if err != nil {
				t.Fatal(err)
			}
			stamp = timestamppb.New(value)
		}
		updated, err := svc.UpdateArticle(ctx, &article.UpdateArticleRequest{
			Article:    &article.Article{Id: created.Id, PublishAt: stamp},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"publish_at"}},
		})
		if err != nil || !proto.Equal(updated.GetPublishAt(), stamp) || updated.GetTitle() != "draft" {
			t.Fatalf("masked update %q: %v, %v", text, updated, err)
		}
		check(stamp, text)
	}
}

func TestArticleUnsignedQueries(t *testing.T) {
	ctx := t.Context()
	store, _ := articleStore(t)
	svc := service.NewArticleService(biz.NewArticleUsecase(data.NewArticleRepo(store)))
	const low, high, last = math.MaxInt64, 1 << 63, math.MaxUint64
	for _, n := range []uint64{last, high, low, 1, 0} {
		// Store the same bits in a signed and an unsigned column.
		_, err := svc.CreateArticle(ctx, &article.CreateArticleRequest{Article: &article.Article{
			Title: "item", Amount: n, Views: int64(n),
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(order, filter string, want ...uint64) {
		t.Helper()
		resp, err := svc.ListArticles(ctx, &article.ListArticlesRequest{OrderBy: order, Filter: filter})
		var got []uint64
		for _, item := range resp.GetArticles() {
			got = append(got, item.Amount)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("order %q filter %q: got %v, %v, want %v", order, filter, got, err, want)
		}
	}
	check("amount", "", 0, 1, low, high, last)
	check("amount desc", "", last, high, low, 1, 0)
	check("views", "", high, last, 0, 1, low)
	check("amount", "views < 0", high, last)
	check("amount", "amount > 9223372036854775807", high, last)
	check("amount", "amount >= 1", 1, low, high, last)
	check("amount", "amount < 1", 0)
	check("amount", "amount <= 1", 0, 1)
	check("amount", "amount = 1", 1)
	check("amount", "amount != 1", 0, low, high, last)
	for _, f := range []string{"amount = -1", "amount = 1.5", "amount < 9223372036854775808", "amount = 18446744073709551616"} {
		if _, err := svc.ListArticles(ctx, &article.ListArticlesRequest{Filter: f}); !kerrors.IsBadRequest(err) {
			t.Errorf("expected InvalidArgument for %q, got %v", f, err)
		}
	}
}
