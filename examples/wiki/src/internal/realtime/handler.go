// Package realtime binds a standard y-websocket server to a Wiki session.
// ygo owns wire framing, state vectors, merge, presence, queues and reconnect.
package realtime

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"github.com/reearth/ygo/cluster"
	"github.com/reearth/ygo/crdt"
	ws "github.com/reearth/ygo/provider/websocket"

	"example.com/wiki/app/internal/document"
)

type Key struct{ Space, ID string }

func (k Key) Room() string { return k.Space + "." + k.ID }
func canonicalID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && value == id.String()
}

func ParseRoom(name string) (Key, bool) {
	space, id, ok := strings.Cut(name, ".")
	if !ok || !canonicalID(space) || !canonicalID(id) {
		return Key{}, false
	}
	return Key{space, id}, true
}

// Grant identifies the lifetime of a particular membership. Rejoining the
// same space with the same role requires a fresh socket and handshake.
type Grant struct {
	ID       int64
	Editable bool
}

// Commit must check the writing grant and durably validate the update in
// the same transaction. A room is just a disposable, hydrated replica.
type Store interface {
	Access(context.Context, Key, string) (Grant, error)
	Commit(context.Context, Key, string, Grant, []byte) error
	Load(context.Context, Key) ([]byte, error)
}

type Handler struct {
	*ws.Server
	store          Store
	prefix, cookie string
}

func New(prefix, cookie string, store Store) *Handler {
	h := &Handler{ws.NewServer(), store, prefix, cookie}
	h.MaxConnections = 1024
	h.MaxRooms = 256
	h.MaxPeersPerRoom = 64
	h.MaxMessageBytes = document.MaxBytes + 1024
	h.MaxUpdateBytes = document.MaxBytes
	h.MaxAwarenessBytesPerRoom = 1 << 20
	h.MaxAwarenessClientsPerRoom = 128
	h.MaxAwarenessClientsPerConn = 1
	h.PeerWriteQueueSize = 128
	h.PeerWriteQueueBytes = 16 << 20
	h.MessageRateLimit = 80
	h.MessageRateBurst = 128
	h.RoomIdleTimeout = time.Minute
	h.Authorize = authorize
	h.OnLoadDocument = h.load
	h.OnPeerUpdate = h.save
	h.OnPeerSend = beforeSend
	return h
}
func (h *Handler) Launch(context.Context) {}

// PeerUpdate expects *ws.PeerClose. A canceled HTTP context instead uses
// the CloseCode interface, otherwise peers see an abnormal disconnect.
type closeCause struct {
	code   int
	reason string
}

func (c closeCause) Error() string            { return c.reason }
func (c closeCause) CloseCode() (int, string) { return c.code, c.reason }

type sessionKey struct{}
type session struct {
	key    Key
	digest string
	grant  Grant
	ctx    context.Context
	cancel context.CancelCauseFunc
	writes chan chan struct{}
}

func authorize(r *http.Request) (ws.ConnectionConfig, bool) {
	s, ok := r.Context().Value(sessionKey{}).(*session)
	if !ok {
		return ws.ConnectionConfig{}, false
	}
	return ws.ConnectionConfig{Identity: s, ReadOnly: !s.grant.Editable, AwarenessWhileReadOnly: true}, true
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, match := strings.CutPrefix(r.URL.Path, h.prefix)
	key, ok := ParseRoom(name)
	// Query parameters from third-party providers are never credentials.
	// Require exactly one session, identical to the browser's unary login.
	cookies := r.CookiesNamed(h.cookie)
	if !ok || !match || len(cookies) != 1 || cookies[0].Value == "" || r.Method != http.MethodGet || len(r.Header.Values("Authorization")) != 0 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	s := &session{key: key, digest: fmt.Sprintf("%x", sha256.Sum256([]byte(cookies[0].Value))), writes: make(chan chan struct{}, 128)}
	var err error
	s.grant, err = h.store.Access(r.Context(), key, s.digest)
	if err != nil || s.grant.ID <= 0 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	// Kratos' unary request deadline is unsuitable for a long-lived socket.
	// ygo closes it on disconnect, shutdown, cancellation or a failed grant.
	s.ctx, s.cancel = context.WithCancelCause(context.WithoutCancel(r.Context()))
	defer s.cancel(nil)
	r = r.WithContext(context.WithValue(s.ctx, sessionKey{}, s))
	r.SetPathValue("room", name)
	go h.watch(s)
	h.Server.ServeHTTP(&guardedUpgrade{ResponseWriter: w, check: func() bool { return h.admitted(s) }}, r)
}

// ygo loads the room before upgrading, and excludes the initial sync and
// awareness frames from OnPeerSend. A grant may change during that load.
// Recheck it at the standard HTTP upgrade boundary for every waiting peer.
type guardedUpgrade struct {
	http.ResponseWriter
	check  func() bool
	denied bool
}

func (w *guardedUpgrade) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if !w.check() {
		w.denied = true
		return nil, nil, errors.New("membership changed")
	}
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func (w *guardedUpgrade) WriteHeader(status int) {
	if w.denied {
		status = http.StatusForbidden
	}
	w.ResponseWriter.WriteHeader(status)
}

func (h *Handler) admitted(s *session) bool {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	grant, err := h.store.Access(ctx, s.key, s.digest)
	return err == nil && ctx.Err() == nil && grant == s.grant
}

// The hook runs under ygo's send lock. Never access SQLite on this stack.
// Keep a frame held until the recipient still has access. On failure cancel
// the socket without releasing that frame. The initial handshake is gated
// separately before the upgrade.
func beforeSend(info ws.PeerSendInfo) <-chan struct{} {
	s, ok := info.Context.Value(sessionKey{}).(*session)
	if !ok {
		panic("missing connection grant")
	}
	ready := make(chan struct{})
	select {
	case s.writes <- ready:
	default:
		s.cancel(closeCause{4205, "slow peer"})
	}
	return ready
}
func (h *Handler) watch(s *session) {
	timer := time.NewTicker(3 * time.Second)
	defer timer.Stop()
	for {
		var ready chan struct{}
		select {
		case <-s.ctx.Done():
			return
		case <-timer.C:
		case ready = <-s.writes:
		}
		if !h.admitted(s) {
			s.cancel(closeCause{4403, "membership changed"})
			return
		}
		if ready != nil {
			close(ready)
		}
	}
}

func (h *Handler) load(ctx context.Context, name string, doc *crdt.Doc) error {
	// Only an authorized join may create a replica. Inject can race the
	// last peer's departure and ask ygo to create a new room; veto that
	// placeholder before reading storage or publishing an idle replica.
	s, ok := ctx.Value(sessionKey{}).(*session)
	if !ok || s.key.Room() != name {
		return ws.ErrRoomNotFound
	}
	raw, err := h.store.Load(ctx, s.key)
	if err != nil {
		return err
	}
	document.BindRoots(doc)
	return crdt.ApplyUpdateV1(doc, raw, nil)
}
func (h *Handler) save(info ws.PeerUpdateInfo, apply func() error) error {
	s, ok := info.Identity.(*session)
	if !ok || !s.grant.Editable || s.key.Room() != info.Room {
		return &ws.PeerClose{Code: 4403, Reason: "no editor grant"}
	}
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	if err := h.store.Commit(ctx, s.key, s.digest, s.grant, info.Update); err != nil {
		if kerrors.Code(err) == http.StatusForbidden {
			return &ws.PeerClose{Code: 4403, Reason: "membership changed"}
		}
		return &ws.PeerClose{Code: 4409, Reason: "update rejected"}
	}
	if err := apply(); err != nil {
		// The durable update won. A force close waits for this peer's
		// read loop, so it must run outside the peer update hook.
		go h.resetReplica(info.Room, info.Doc)
		return &ws.PeerClose{Code: 4205, Reason: "reload committed draft"}
	}
	return nil
}

// Notify after a committed write through another API (e.g. case intake).
// A room that has no active replica will hydrate from the same log on join.
func (h *Handler) Notify(ctx context.Context, key Key) {
	name := key.Room()
	// During the first join GetDoc is nil until OnLoadDocument returns.
	// Rooms includes loading placeholders. Inject waits for that load and
	// then merges this commit even when the loader read an older snapshot.
	resident := h.GetDoc(name)
	if resident == nil && !slices.Contains(h.Rooms(), name) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	raw, err := h.store.Load(ctx, key)
	if err == nil {
		err = h.Inject(ctx, cluster.Inbound{Room: name, Kind: cluster.KindSync, Data: raw})
	}
	if err != nil && !errors.Is(err, ws.ErrRoomNotFound) {
		h.resetReplica(name, resident)
	}
}

// Give cleanup its own deadline even if the notification timed out. ygo
// allows CloseRoomWithin only from a Server.Apply callback. Pin the exact
// instance there so delayed recovery cannot evict a replacement room.
func (h *Handler) resetReplica(name string, stale *crdt.Doc) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var busy bool
		_ = h.Apply(ctx, name, func(doc *crdt.Doc, _ func(func(*crdt.Transaction))) {
			if stale != nil && stale != doc {
				return
			}
			stale = doc
			err := h.CloseRoomWithinContext(ctx, name, doc, true)
			busy = errors.Is(err, ws.ErrRoomInUse)
		})
		if !busy {
			return
		}
		// A simultaneous Inject can temporarily hold another reference.
		select {
		case <-ctx.Done():
		case <-time.After(25 * time.Millisecond):
		}
	}
}
