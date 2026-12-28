package biz

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"

	"example.com/wiki/api/space/v1/rbac"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

type documentKey struct{ space, id string }
type liveRooms struct {
	mu      sync.Mutex
	members map[documentKey]map[*participant]bool
}
type participant struct {
	key     documentKey
	peer    wiki.LivePeer
	changed chan struct{}
	after   int64
	send    func(*wiki.LiveDocumentResponse) error
}

// The durable cursor drives replay of opaque Yjs updates. Browser replicas merge
// the bytes, so these in-memory notifications can be coalesced or lost.
func (r *liveRooms) change(p *participant, leave bool, position *wiki.LiveDocumentRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.members == nil {
		r.members = make(map[documentKey]map[*participant]bool)
	}
	room := r.members[p.key]
	if room == nil {
		room = make(map[*participant]bool)
		r.members[p.key] = room
	}
	if leave {
		delete(room, p)
	} else {
		room[p] = true
	}
	if position != nil {
		p.peer.Focus = position.Focus
		p.peer.Cursor = position.Cursor
	}
	for other := range room {
		if other != p {
			select {
			case other.changed <- struct{}{}:
			default:
			}
		}
	}
	if len(room) == 0 {
		delete(r.members, p.key)
	}
}
func (r *liveRooms) peers(p *participant) []*wiki.LivePeer {
	r.mu.Lock()
	defer r.mu.Unlock()
	peers := []*wiki.LivePeer{}
	for member := range r.members[p.key] {
		copy := member.peer
		peers = append(peers, &copy)
	}
	return peers
}
func (app *Workspace) LiveDocument(ctx context.Context, recv func() (*wiki.LiveDocumentRequest, error), send func(*wiki.LiveDocumentResponse) error) error {
	actor, err := app.Session(ctx, SessionToken(ctx))
	if err != nil {
		return err
	}
	first, err := recv()
	if err != nil {
		return err
	}
	if first.SpaceId == "" || first.Id == "" || len(first.Payload) > 0 || first.Mutation != "" {
		return invalid("请先选择文档")
	}
	p := &participant{key: documentKey{first.SpaceId, first.Id}, peer: wiki.LivePeer{Client: uuid.NewString(), Author: actor.Name}, changed: make(chan struct{}, 1), send: send}
	// Never expose presence before both membership and document ownership are checked.
	if err = app.pushLive(ctx, p, nil); err != nil {
		return err
	}
	app.live.change(p, false, nil)
	defer app.live.change(p, true, nil)
	select {
	case p.changed <- struct{}{}:
	default:
	}
	return app.listenLive(ctx, p, recv)
}

type liveFrame struct {
	request *wiki.LiveDocumentRequest
	err     error
}

func readFrames(ctx context.Context, frames chan<- liveFrame, recv func() (*wiki.LiveDocumentRequest, error)) {
	for {
		request, err := recv()
		select {
		case frames <- liveFrame{request, err}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}
func (app *Workspace) listenLive(ctx context.Context, p *participant, recv func() (*wiki.LiveDocumentRequest, error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	frames := make(chan liveFrame)
	go readFrames(ctx, frames, recv)
	timer := time.NewTicker(4 * time.Second)
	defer timer.Stop()
	for {
		var req *wiki.LiveDocumentRequest
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frame := <-frames:
			if frame.err == io.EOF {
				return nil
			}
			if frame.err != nil {
				return frame.err
			}
			req = frame.request
		case <-p.changed:
		case <-timer.C:
		}
		if err := app.pushLive(ctx, p, req); err != nil {
			return err
		}
	}
}
func (app *Workspace) pushLive(ctx context.Context, p *participant, req *wiki.LiveDocumentRequest) error {
	actor, err := app.Session(ctx, SessionToken(ctx))
	if err != nil {
		return err
	}
	role, err := app.Role(WithUser(ctx, actor), p.key.space)
	if err != nil {
		return err
	}
	if !rbac.HasPermission(role, "wiki:read") {
		return Denied()
	}
	change := Mutation{ID: p.key.id, Space: p.key.space, After: p.after, Peer: Presence{Client: p.peer.Client, Author: actor.Name}}
	if req != nil {
		if req.Id != "" || req.SpaceId != "" || len(req.Cursor) > 4096 || len(req.Focus) > 128 || len(req.Mutation) > 128 {
			return Denied()
		}
		if len(req.Payload) > 0 {
			if !rbac.HasPermission(role, "wiki:write") {
				return Denied()
			}
			change.Payload = req.Payload
			change.Key = req.Mutation
		} else {
			app.live.change(p, false, req)
			return nil
		}
	}
	return app.flushLive(ctx, p, role, change)
}
func (app *Workspace) flushLive(ctx context.Context, p *participant, role string, change Mutation) error {
	for {
		batch, err := app.ApplyChanges(ctx, change)
		if err != nil {
			return err
		}
		p.after = batch.Cursor
		if len(change.Payload) > 0 {
			app.live.change(p, false, nil)
		}
		if err = p.send(&wiki.LiveDocumentResponse{Role: role, Client: p.peer.Client, Updates: batch.Updates, Ack: change.Key, Peers: app.live.peers(p)}); err != nil {
			return err
		}
		if len(batch.Updates) < 250 {
			return nil
		}
		change.After = p.after
		change.Payload = nil
		change.Key = ""
	}
}
