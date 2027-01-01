package integration

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/types/known/durationpb"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/conf"
	"example.com/wiki/internal/document"
	"example.com/wiki/internal/server"
	"example.com/wiki/internal/service"
)

type liveTest struct {
	*testing.T
	ctx       context.Context
	client    pb.WikiServiceHTTPClient
	registrar *server.Registrar
	space, id string
	url       string
	work      *biz.Workspace
}

func newLiveTest(t *testing.T) (liveTest, *fixture, string, string) {
	// This includes creating two seeded accounts and starting the standalone
	// npm provider. Keep a separate deadline for each actual RPC below.
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	t.Cleanup(cancel)
	store := newTestData(t)
	store.db.SetMaxOpenConns(1)
	if err := store.exec(ctx, store.statement("PRAGMA busy_timeout=3000", "SET lock_timeout='3s'")); err != nil {
		t.Fatal(err)
	}
	work := store.work
	_, owner, err := work.Signup(ctx, "a@example.org", "Alice", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	_, editor, err := work.Signup(ctx, "b@example.org", "Bob", rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	opts := server.NewServerOptions(slog.Default(), work)
	registrar := server.NewRegistrar(opts, service.NewSpaceService(store.deps.Space, work), service.NewMetaSchemaService(store.deps.MetaSchema, work), service.NewRefreshService(work), service.NewSourceService(store.deps.Source, work), service.NewWikiService(store.deps.WikiPage, work), service.NewRetrievalService(work))
	protoValidator, err := server.NewProtoValidator()
	if err != nil {
		t.Fatal(err)
	}
	// A shared CI worker may run the browser and compiler concurrently.
	// Limit each test RPC separately and leave room for its error response.
	const timeout = 20 * time.Second
	cfg := &conf.Server{Http: &conf.Server_HTTP{Timeout: durationpb.New(timeout)}}
	srv := httptest.NewServer(server.NewHTTPServer(cfg, registrar, work, protoValidator))
	t.Cleanup(srv.Close)
	transport, err := khttp.NewClient(ctx, khttp.WithEndpoint(srv.URL), khttp.WithTimeout(timeout+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	l := liveTest{T: t, registrar: registrar, ctx: ctx, url: srv.URL, work: work, client: pb.NewWikiServiceHTTPClient(transport)}
	if err = store.db.QueryRowContext(ctx, "SELECT space_id,id FROM library_items JOIN members USING(space_id) WHERE email='a@example.org' LIMIT 1").Scan(&l.space, &l.id); err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.ExecContext(ctx, "INSERT INTO members VALUES(?, 'b@example.org','editor')", l.space); err != nil {
		t.Fatal(err)
	}
	return l, store, owner, editor
}
func (l liveTest) persisted(token string) *pb.DocumentStatusResponse {
	l.Helper()
	header := http.Header{"Cookie": {"wiki_session=" + token}}
	status, err := l.client.DocumentStatus(l.ctx, &pb.DocumentStatusRequest{SpaceId: l.space, Id: l.id}, khttp.Header(&header))
	checkCall(l.T, err)
	return status
}
func (l liveTest) complete(token string, seen *pb.DocumentStatusResponse) (*pb.SaveCompleteDocumentResponse, error) {
	l.Helper()
	header := http.Header{"Cookie": {"wiki_session=" + token}}
	return l.client.SaveCompleteDocument(l.ctx, &pb.SaveCompleteDocumentRequest{
		SpaceId: l.space, Id: l.id, Title: seen.Title, BaseVersion: seen.Version, Sequence: seen.Sequence, Snapshot: seen.Persisted,
	}, khttp.Header(&header))
}

func TestLiveDocument(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	ctx := l.ctx
	var err error
	l.id, err = l.work.SaveItem(ctx, l.space, biz.LibraryItem{Title: "共同观察", Kind: "doc"}, false, document.New().Append("原稿🌙"))
	checkCall(t, err)
	status := l.persisted(owner)
	cmd := exec.CommandContext(ctx, "node", "../../../web/test/y-websocket.mjs")
	var log bytes.Buffer
	cmd.Stderr = &log
	in, err := cmd.StdinPipe()
	checkCall(t, err)
	out, err := cmd.StdoutPipe()
	checkCall(t, err)
	checkCall(t, cmd.Start())
	defer in.Close()
	enc, scan := json.NewEncoder(in), bufio.NewScanner(out)
	send := func(data any, expect string) {
		t.Helper()
		checkCall(t, enc.Encode(data))
		if !scan.Scan() || scan.Text() != expect {
			_ = in.Close()
			err := cmd.Wait()
			t.Fatalf("provider expected %s but returned %q, %v, %s", expect, scan.Text(), err, log.String())
		}
	}
	send(map[string]any{"endpoint": "ws" + strings.TrimPrefix(l.url, "http") + status.ServerPath, "room": status.Room, "owner": owner, "editor": editor}, "persisted")
	status = l.persisted(owner)
	if status.Sequence < 4 || !status.Dirty {
		t.Fatal("missing draft after rebroadcast")
	}
	before, err := l.work.Read(ctx, l.space, l.id, "")
	checkCall(t, err)
	if before.Content != "原稿🌙" || before.Cursor != status.Version {
		t.Fatal("a websocket edit committed a full revision", before.Content)
	}
	checkCall(t, store.Manage(ctx, l.space, "a@example.org", "role", biz.Member{Email: "b@example.org", Role: "viewer"}))
	if _, err = l.complete(editor, status); err == nil {
		t.Fatal("a reader committed a revision after demotion")
	}
	_, err = l.work.ApplyChanges(ctx, biz.Mutation{Space: l.space, ID: l.id, Key: "outside", Payload: document.New().Append("外部写入"), Peer: biz.Presence{Client: "local"}})
	checkCall(t, err)
	send(map[string]any{"persisted": status.Persisted}, "viewer")
	_, err = store.db.ExecContext(ctx, "DELETE FROM members WHERE space_id=? AND email='b@example.org'", l.space)
	checkCall(t, err)
	checkCall(t, enc.Encode(true))
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v: %s", err, log.String())
	}
	after := l.persisted(owner)
	if !after.Dirty || after.Version != before.Cursor {
		t.Fatal("a draft advanced the source clock")
	}
	if _, err = l.complete(owner, status); err == nil {
		t.Fatal("stale save accepted")
	}
	saved, err := l.complete(owner, after)
	checkCall(t, err)
	if current := l.persisted(owner); current.Dirty || current.Version != saved.Version || current.Version == before.Cursor {
		t.Fatal("complete version did not advance")
	}
	snap, err := l.work.Read(ctx, l.space, l.id, "")
	checkCall(t, err)
	if !strings.Contains(snap.Content, "读甲稿🌙乙") || !strings.Contains(snap.Content, "外部写入") || strings.Contains(snap.Content, "拒绝") {
		t.Fatal(snap.Content)
	}
}

func TestLiveDocumentIsolation(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	state := l.persisted(owner)
	url := "ws" + strings.TrimPrefix(l.url, "http") + state.ServerPath + "/"
	deny := func(token, room, origin string) {
		t.Helper()
		header := http.Header{"Cookie": {"wiki_session=" + token}}
		if origin != "" {
			header.Set("Origin", origin)
		}
		c, res, err := websocket.DefaultDialer.DialContext(l.ctx, url+room, header)
		if err == nil {
			_ = c.Close()
			t.Fatal("forbidden room accepted connection")
		}
		if res == nil || res.StatusCode != http.StatusForbidden {
			t.Fatal("unexpected status", err, res)
		}
		_ = res.Body.Close()
	}
	_, err := store.db.ExecContext(l.ctx, "DELETE FROM members WHERE space_id=? AND email='b@example.org'", l.space)
	checkCall(t, err)
	deny(editor, state.Room, "")
	deny("", state.Room, "")
	deny(owner, state.Room, "https://unrelated.example.org")
	checkCall(t, store.db.QueryRowContext(l.ctx, "SELECT id FROM library_items WHERE space_id<>? LIMIT 1", l.space).Scan(&l.id))
	deny(owner, l.space+"."+l.id, "")
}
