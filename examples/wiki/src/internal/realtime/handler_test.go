package realtime

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"example.com/wiki/app/internal/document"
)

// A production WebSocket server, with controlled transitions at the storage
// boundary that cannot be timed deterministically in a browser.
type accessFixture struct {
	denied, failLoad, revokeOnLoad, renewOnLoad atomic.Bool
	epoch                                       atomic.Int64
	loads, writes                               atomic.Int32
}

func (s *accessFixture) Access(context.Context, Key, string) (Grant, error) {
	if s.denied.Load() {
		return Grant{}, errors.New("no current grant")
	}
	return Grant{ID: 1 + s.epoch.Load(), Editable: true}, nil
}
func (s *accessFixture) Load(context.Context, Key) ([]byte, error) {
	s.loads.Add(1)
	if s.failLoad.Load() {
		return nil, errors.New("checkpoint unavailable")
	}
	if s.revokeOnLoad.Load() {
		s.denied.Store(true)
	}
	if s.renewOnLoad.Load() {
		s.epoch.Add(1)
	}
	return document.New().Append("private draft"), nil
}
func (s *accessFixture) Commit(context.Context, Key, string, Grant, []byte) error {
	s.writes.Add(1)
	return errors.New("unexpected write")
}

func serveRoom(t *testing.T, store Store) (*Handler, string, string) {
	t.Helper()
	handler := New("/live/", "session", store)
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := handler.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		server.Close()
	})
	room := Key{Space: uuid.NewString(), ID: uuid.NewString()}.Room()
	return handler, room, "ws" + strings.TrimPrefix(server.URL, "http") + "/live/" + room
}

func TestCanonicalRoom(t *testing.T) {
	key := Key{Space: uuid.NewString(), ID: uuid.NewString()}
	if got, ok := ParseRoom(key.Room()); !ok || got != key {
		t.Fatal("canonical room rejected")
	}
	for _, name := range []string{
		"", key.ID, key.Room() + ".dup", key.Room() + "?role=owner",
		key.Room() + "#another", key.Room() + "%2ftail", key.Room() + "/tail",
		"urn:uuid:" + key.Room(), key.Space + ".{" + key.ID + "}",
		strings.ReplaceAll(key.Room(), "-", ""), "AAAAAAAA" + key.Room()[8:],
	} {
		if _, ok := ParseRoom(name); ok {
			t.Errorf("noncanonical room %q accepted", name)
		}
	}
}

type scopedAccess struct {
	accessFixture
	allowed Key
}

func (s *scopedAccess) Access(ctx context.Context, key Key, digest string) (Grant, error) {
	if key != s.allowed || digest != fmt.Sprintf("%x", sha256.Sum256([]byte("member"))) {
		return Grant{}, errors.New("wrong document or session")
	}
	return s.accessFixture.Access(ctx, key, digest)
}

func TestRoomBindsCookieAndDocument(t *testing.T) {
	store := &scopedAccess{}
	h, room, address := serveRoom(t, store)
	store.allowed, _ = ParseRoom(room)
	headers := http.Header{"Cookie": {"session=member"}}
	other := func(key Key) string { return strings.TrimSuffix(address, room) + key.Room() }
	for _, tc := range []struct {
		url     string
		headers http.Header
	}{
		{address + "?session=member&user=owner", nil},
		{address + "?session=member", http.Header{"Cookie": {"session=other"}}},
		{address, http.Header{"Cookie": {"session=member; session=other"}}},
		{address, http.Header{"Cookie": {"session=member"}, "Authorization": {"Bearer other"}}},
		{other(Key{Space: store.allowed.Space, ID: uuid.NewString()}), headers},
		{other(Key{Space: uuid.NewString(), ID: store.allowed.ID}), headers},
	} {
		conn, res, err := websocket.DefaultDialer.DialContext(t.Context(), tc.url, tc.headers)
		if err == nil {
			_ = conn.Close()
			t.Fatal("unexpected room upgrade")
		}
		if res == nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("expected denial, got %d", res.StatusCode)
		}
	}
	if store.loads.Load() != 0 {
		t.Fatal("denied request loaded the draft")
	}
	// Standard client params are tolerated, and cannot redirect the room.
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), address+"?room=other&role=owner", headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if store.loads.Load() != 1 || h.GetDoc(room) == nil || h.GetDoc("other") != nil {
		t.Fatal("query parameters redirected the room")
	}
}

func TestAdmissionAndLoadFailure(t *testing.T) {
	store := &accessFixture{}
	h, room, url := serveRoom(t, store)
	headers := http.Header{"Cookie": {"session=member"}}
	deny := func(status int) {
		t.Helper()
		conn, response, err := websocket.DefaultDialer.DialContext(t.Context(), url, headers)
		if err == nil {
			_ = conn.Close()
			t.Fatal("room upgrade succeeded despite denied access or load")
		}
		if response == nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != status || h.GetDoc(room) != nil {
			t.Fatalf("status %d or a leaked room", response.StatusCode)
		}
	}
	store.denied.Store(true)
	deny(http.StatusForbidden)
	if store.loads.Load() != 0 {
		t.Fatal("loaded a room before checking the current grant")
	}
	store.denied.Store(false)
	store.failLoad.Store(true)
	deny(http.StatusInternalServerError)
	store.failLoad.Store(false)
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if kind, _, err := conn.ReadMessage(); err != nil || kind != websocket.BinaryMessage {
		t.Fatalf("recovery did not hydrate a real room: %v", err)
	}
	if store.loads.Load() != 2 || store.writes.Load() != 0 {
		t.Fatal("failed room was reused or a write escaped")
	}
}

func TestRevokedDuringBootstrap(t *testing.T) {
	t.Run("removed", func(t *testing.T) {
		store := &accessFixture{}
		store.revokeOnLoad.Store(true)
		denyDuringLoad(t, store)
	})
	t.Run("rejoined with same role", func(t *testing.T) {
		store := &accessFixture{}
		store.renewOnLoad.Store(true)
		denyDuringLoad(t, store)
	})
}

func denyDuringLoad(t *testing.T, store *accessFixture) {
	t.Helper()
	_, _, url := serveRoom(t, store)
	conn, response, err := websocket.DefaultDialer.DialContext(t.Context(), url, http.Header{"Cookie": {"session=member"}})
	if err == nil {
		_ = conn.Close()
		t.Fatal("lost grant allowed initial sync and awareness frames")
	}
	if response == nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden || store.loads.Load() != 1 || store.writes.Load() != 0 {
		t.Fatalf("grant lost during hydration: status %d", response.StatusCode)
	}
}

func TestRenewedGrantStopsActivePeer(t *testing.T) {
	store := &accessFixture{}
	h, room, url := serveRoom(t, store)
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, http.Header{"Cookie": {"session=member"}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err = conn.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	// Apply a change through a different API. The old peer must be closed
	// before the next frame even though its current role is still editor.
	store.epoch.Add(1)
	key, _ := ParseRoom(room)
	h.Notify(t.Context(), key)
	if _, _, err = conn.ReadMessage(); !websocket.IsCloseError(err, 4403) {
		t.Fatalf("old connection received data or wrong close status: %v", err)
	}
}
