package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/data"
	"example.com/wiki/internal/server"
	"example.com/wiki/internal/service"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/types/known/durationpb"
)

type liveTest struct {
	*testing.T
	ctx       context.Context
	client    pb.WikiServiceHTTPClient
	space, id string
	url       string
	work      *biz.Workspace
}

func (l liveTest) connect(token string) pb.WikiService_LiveDocumentClient {
	l.Helper()
	header := http.Header{"Cookie": {"wiki_session=" + token}}
	stream, err := l.client.LiveDocument(l.ctx, khttp.Header(&header))
	if err != nil {
		l.Fatal(err)
	}
	if err = stream.Send(&pb.LiveDocumentRequest{SpaceId: l.space, Id: l.id}); err != nil {
		l.Fatal(err)
	}
	l.Cleanup(func() { _ = stream.CloseSend() })
	return stream
}
func (l liveTest) wait(stream pb.WikiService_LiveDocumentClient, match func(*pb.LiveDocumentResponse) bool) {
	l.Helper()
	for {
		msg, err := stream.Recv()
		if err != nil {
			l.Fatal(err)
		}
		if match(msg) {
			return
		}
	}
}
func newLiveTest(t *testing.T) (liveTest, *fixture, string, string) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	store := newTestData(t)
	store.db.SetMaxOpenConns(1)
	if err := store.exec(ctx, "PRAGMA busy_timeout=3000"); err != nil {
		t.Fatal(err)
	}
	events := biz.NewEventBus()
	spaces := biz.NewSpaceUsecase(data.NewSpaceRepo(store.port), store, events, biz.NewAuditUsecase(events))
	pages := biz.NewWikiPageUsecase(data.NewWikiPageRepo(store.port), events, spaces)
	work := biz.NewWorkspace(store, spaces, nil, pages, nil, nil, nil)
	_, owner, err := work.Signup(ctx, "a@example.org", "Alice", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	_, editor, err := work.Signup(ctx, "b@example.org", "Bob", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	app := biz.NewApplication(work, nil)
	opts := server.NewServerOptions(slog.Default(), app)
	registrar := server.NewRegistrar(opts, service.NewSpaceService(spaces, app), nil, nil, nil, service.NewWikiService(pages, app), nil)
	protoValidator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	// Match configs/config.yaml. Changing a password runs two bcrypt operations.
	cfg := &conf.Server{Http: &conf.Server_HTTP{Timeout: durationpb.New(5 * time.Second)}}
	srv := httptest.NewServer(server.NewHTTPServer(cfg, registrar, app, protoValidator))
	t.Cleanup(srv.Close)
	transport, err := khttp.NewClient(ctx, khttp.WithEndpoint(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	l := liveTest{T: t, ctx: ctx, url: srv.URL, work: work, client: pb.NewWikiServiceHTTPClient(transport)}
	if err = store.db.QueryRowContext(ctx, "SELECT space_id,id FROM library_items JOIN members USING(space_id) WHERE email='a@example.org' LIMIT 1").Scan(&l.space, &l.id); err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.ExecContext(ctx, "INSERT INTO members VALUES(?, 'b@example.org','editor')", l.space); err != nil {
		t.Fatal(err)
	}
	return l, store, owner, editor
}
func TestLiveDocument(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	ctx := l.ctx
	var err error
	a := l.connect(owner)
	l.wait(a, func(m *pb.LiveDocumentResponse) bool { return len(m.Updates) > 0 })
	b := l.connect(editor)
	l.wait(b, func(m *pb.LiveDocumentResponse) bool { return len(m.Peers) == 2 })
	if err = b.Send(&pb.LiveDocumentRequest{Focus: "paragraph", Cursor: "relative"}); err != nil {
		t.Fatal(err)
	}
	l.wait(a, func(m *pb.LiveDocumentResponse) bool {
		for _, p := range m.Peers {
			if p.Author == "Bob" && p.Focus == "paragraph" && p.Cursor == "relative" {
				return true
			}
		}
		return false
	})
	change := &pb.LiveDocumentRequest{Mutation: "once", Payload: []byte("delta")}
	if err = b.Send(change); err != nil {
		t.Fatal(err)
	}
	l.wait(b, func(m *pb.LiveDocumentResponse) bool { return m.Ack == "once" })
	l.wait(a, func(m *pb.LiveDocumentResponse) bool {
		return len(m.Updates) == 1 && bytes.Equal(m.Updates[0], change.Payload)
	})
	if err = b.CloseSend(); err != nil {
		t.Fatal(err)
	}
	l.wait(a, func(m *pb.LiveDocumentResponse) bool { return len(m.Peers) == 1 })
	b = l.connect(editor)
	l.wait(b, func(m *pb.LiveDocumentResponse) bool {
		return len(m.Updates) > 1 && bytes.Equal(m.Updates[len(m.Updates)-1], change.Payload)
	})
	if err = b.Send(change); err != nil {
		t.Fatal(err)
	}
	l.wait(b, func(m *pb.LiveDocumentResponse) bool { return m.Ack == "once" && len(m.Updates) == 0 })
	if err = store.Manage(ctx, l.space, "a@example.org", "role", biz.Member{Email: "b@example.org", Role: "viewer"}); err != nil {
		t.Fatal(err)
	}
	if err = b.Send(&pb.LiveDocumentRequest{Mutation: "blocked", Payload: []byte("no")}); err != nil {
		t.Fatal(err)
	}
	for {
		if _, err = b.Recv(); err != nil {
			break
		}
	}
	l.wait(a, func(m *pb.LiveDocumentResponse) bool { return len(m.Peers) == 1 })
	var count int
	if err = store.db.QueryRowContext(ctx, "SELECT count(*) FROM library_updates WHERE item_id=? AND mutation IN ('once','blocked')", l.id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("updates %d: %v", count, err)
	}
}
func TestLiveDocumentIsolation(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	if _, err := store.db.ExecContext(l.ctx, "DELETE FROM members WHERE space_id=? AND email='b@example.org'", l.space); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{editor, ""} {
		stream := l.connect(token)
		if reply, err := stream.Recv(); err == nil || reply != nil {
			t.Fatal("unauthorized session received data")
		}
	}
	if err := store.db.QueryRowContext(l.ctx, "SELECT id FROM library_items WHERE space_id<>? LIMIT 1", l.space).Scan(&l.id); err != nil {
		t.Fatal(err)
	}
	if reply, err := l.connect(owner).Recv(); err == nil || reply != nil {
		t.Fatal("cross-space access accepted")
	}
}
