package realtime

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/reearth/ygo/crdt"
	ws "github.com/reearth/ygo/provider/websocket"
	ygsync "github.com/reearth/ygo/sync"

	"example.com/wiki/app/internal/document"
)

// Pause one read after it has captured its checkpoint. A second read
// observes the newly committed replacement, including the deletion.
type checkpointGate struct {
	accessFixture
	initial, current         []byte
	pause                    int32
	entered, second, release chan struct{}
	unlock                   func()
}

func pausedRead(t *testing.T, at int32) *checkpointGate {
	t.Helper()
	r := document.New()
	s := &checkpointGate{
		initial: r.Append("old draft"), pause: at,
		entered: make(chan struct{}), second: make(chan struct{}), release: make(chan struct{}),
	}
	r.Replace("approved correction")
	var err error
	if s.current, err = r.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	s.unlock = sync.OnceFunc(func() { close(s.release) })
	return s
}

func (s *checkpointGate) Load(ctx context.Context, _ Key) ([]byte, error) {
	n := s.loads.Add(1)
	if n == 2 {
		close(s.second)
	}
	if n == s.pause {
		close(s.entered)
		select {
		case <-s.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if n == 1 {
		return s.initial, nil
	}
	return s.current, nil
}

func joinRoom(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, http.Header{"Cookie": {"session=member"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if err = c.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}

func handshake(t *testing.T, c *websocket.Conn) *crdt.Doc {
	t.Helper()
	doc := crdt.New()
	document.BindRoots(doc)
	if err := c.WriteMessage(websocket.BinaryMessage, append([]byte{0}, ygsync.EncodeSyncStep1(doc)...)); err != nil {
		t.Fatal(err)
	}
	for {
		_, frame, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if len(frame) == 0 || frame[0] != 0 {
			continue
		}
		if _, err = ygsync.ApplySyncMessage(doc, frame[1:], nil); err != nil {
			t.Fatal(err)
		}
		if kind, _, _ := ygsync.ReadSyncMessage(frame[1:]); kind == ygsync.MsgSyncStep2 {
			return doc
		}
	}
}

func TestNotifyDuringFirstJoin(t *testing.T) {
	s := pausedRead(t, 1)
	h, room, url := serveRoom(t, s)
	defer s.unlock()
	key, _ := ParseRoom(room)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-s.entered:
			h.Notify(t.Context(), key)
		case <-t.Context().Done():
		}
	}()
	// Release the initial read only after Notify saw the placeholder, or
	// after a buggy Notify returned early and dropped the replacement.
	go func() {
		select {
		case <-s.second:
		case <-done:
		}
		s.unlock()
	}()
	c := joinRoom(t, url)
	<-done
	peer := handshake(t, c)
	want := document.New()
	if err := want.Apply(s.current); err != nil {
		t.Fatal(err)
	}
	if s.loads.Load() != 2 || !want.Matches(crdt.EncodeSnapshot(crdt.CaptureSnapshot(peer))) {
		t.Fatal("first peer missed the replacement or the deletion committed during bootstrap")
	}
}

func TestNotifyAfterRoomClosed(t *testing.T) {
	s := pausedRead(t, 2)
	h, room, url := serveRoom(t, s)
	defer s.unlock()
	key, _ := ParseRoom(room)
	handshake(t, joinRoom(t, url))
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Notify(t.Context(), key)
	}()
	select {
	case <-s.entered:
	case <-done:
		t.Fatal("notification missed a resident room")
	}
	if err := h.CloseRoom(room, true); err != nil {
		t.Fatal(err)
	}
	s.unlock()
	<-done
	h.Notify(t.Context(), key)
	if len(h.Rooms()) != 0 || s.loads.Load() != 2 {
		t.Fatal("late notification resurrected an empty room")
	}
}

// Simulate a durable commit followed by a replica-local resource failure.
// The sender and a second peer must both leave the old instance.
type committedStore struct{ *checkpointGate }

func (s committedStore) Commit(context.Context, Key, string, Grant, []byte) error {
	s.writes.Add(1)
	return nil
}

func TestRecoverCommittedPeerUpdate(t *testing.T) {
	s := committedStore{pausedRead(t, 0)}
	h, room, url := serveRoom(t, s)
	unloaded := make(chan struct{})
	once := sync.OnceFunc(func() { close(unloaded) })
	h.OnUnloadDocument = func(context.Context, string) { once() }
	h.OnPeerUpdate = func(info ws.PeerUpdateInfo, _ func() error) error {
		return h.save(info, func() error { return errors.New("replica limit") })
	}
	handshake(t, joinRoom(t, url))
	sender := joinRoom(t, url)
	handshake(t, sender)
	old := h.GetDoc(room)
	if err := sender.WriteMessage(websocket.BinaryMessage, append([]byte{0}, ygsync.EncodeUpdate(s.current)...)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-unloaded:
	case <-time.After(15 * time.Second):
		t.Fatal("stale room was not evicted after an in-memory apply failure")
	}
	fresh := handshake(t, joinRoom(t, url))
	want := document.New()
	if err := want.Apply(s.current); err != nil {
		t.Fatal(err)
	}
	if s.writes.Load() != 1 || !want.Matches(crdt.EncodeSnapshot(crdt.CaptureSnapshot(fresh))) {
		t.Fatal("fresh room did not recover the committed replacement exactly once")
	}
	reloaded := h.GetDoc(room)
	h.resetReplica(room, old)
	if reloaded == nil || reloaded == old || h.GetDoc(room) != reloaded {
		t.Fatal("late recovery evicted a different room instance")
	}
}
