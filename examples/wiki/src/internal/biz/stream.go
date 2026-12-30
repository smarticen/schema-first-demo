package biz

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"example.com/wiki/api/space/v1/rbac"
	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Yjs clients use a standard room. This RPC discovers the path and proves
// persistence, which the provider's initial "sync" event does not imply.
func (work *Workspace) DocumentStatus(ctx context.Context, req *wiki.DocumentStatusRequest) (*wiki.DocumentStatusResponse, error) {
	key, err := documentRoom(ctx, req.SpaceId, req.Id)
	if err != nil {
		return nil, err
	}
	out := &wiki.DocumentStatusResponse{ServerPath: strings.TrimSuffix(gen.CollaborationPrefix, "/"), Room: key.Room(), SupportsBlockOrder: true}
	err = work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.recheck(ctx, key.Space); err != nil {
			return err
		}
		var err error
		out.Role, err = work.Role(ctx, key.Space)
		if err != nil || !rbac.HasPermission(out.Role, "wiki:read") {
			return Denied()
		}
		d, err := work.store.documentDraft(ctx, key)
		if err != nil {
			return err
		}
		// This marker contains only the space and the lifetime of this
		// member's grant. Neither a cookie nor an authentication token.
		if g, ok := ctx.Value(grantKey{}).(grant); ok && g.membership > 0 {
			out.GrantId = digest("member/" + key.Space + "/" + strconv.FormatInt(g.membership, 10))
		}
		out.Persisted, out.Sequence = d.doc.Snapshot(), d.sequence
		out.Version, out.Dirty, out.Title = d.version, d.dirty, d.title
		return nil
	})
	return out, err
}

func (work *Workspace) Collaboration() http.Handler { return work.live }

// Existing WebSockets and their companion RPCs follow the same grant.
// A new member joining this space does not end an unrelated edit session.
func roomRole(ctx context.Context, db gen.Statements, session, space, id string) (string, int64, error) {
	var role string
	var membership int64
	err := db.One(ctx, gen.QueryLiveAccess, session, space, id).Scan(&role, &membership)
	if err != nil || membership <= 0 || !rbac.HasPermission(role, "wiki:read") {
		return "", 0, Denied()
	}
	return role, membership, nil
}

func (data *State) Access(ctx context.Context, key realtime.Key, session string) (realtime.Grant, error) {
	role, membership, err := roomRole(ctx, data, session, key.Space, key.ID)
	if err != nil {
		return realtime.Grant{}, err
	}
	return realtime.Grant{ID: membership, Editable: rbac.HasPermission(role, "wiki:write")}, nil
}

func (work *Workspace) authorizeRoom(ctx context.Context, session, space, id, method string) (context.Context, error) {
	role, membership, err := roomRole(ctx, work.store, session, space, id)
	if err != nil {
		// Authenticate has already checked the session. Only a caller who
		// could perform the operation in this space gets a missing-room
		// response. Never consult another space to distinguish why it is absent.
		permission := "wiki:write"
		if method == "DocumentStatus" {
			permission = "wiki:read"
		}
		if local, accessErr := work.Role(ctx, space); accessErr == nil && rbac.HasPermission(local, permission) {
			var found bool
			if queryErr := work.store.One(ctx, gen.QueryStmtSync, id, space).Scan(&found); queryErr == nil && !found {
				return nil, gen.ErrSourceNotFound
			}
		}
		return nil, err
	}
	g := grant{id: User(ctx).principalID(), role: role, space: space, session: session, room: id, membership: membership}
	return context.WithValue(ctx, grantKey{}, g), nil
}

func (work *Workspace) recheckRoom(ctx context.Context, g grant) error {
	role, membership, err := roomRole(ctx, work.store, g.session, g.space, g.room)
	if err != nil || membership != g.membership || role != g.role {
		return Denied()
	}
	return nil
}

func documentRoom(ctx context.Context, space, id string) (realtime.Key, error) {
	if err := boundRoom(ctx, space, id); err != nil {
		return realtime.Key{}, err
	}
	return realtime.Key{Space: space, ID: id}, nil
}

func boundRoom(ctx context.Context, space, id string) error {
	g, request := ctx.Value(grantKey{}).(grant)
	if request && (g.room == "" || g.space != space || g.room != id) {
		return Denied()
	}
	return nil
}

func (data *State) Commit(ctx context.Context, key realtime.Key, session string, admitted realtime.Grant, update []byte) error {
	if len(update) == 0 || len(update) > document.MaxBytes {
		return document.ErrUpdate
	}
	return data.InTx(ctx, func(ctx context.Context) error {
		current, err := data.Access(ctx, key, session)
		if err != nil || !current.Editable || current != admitted {
			return Denied()
		}
		// A reconnect can send an already integrated Step 2 or deletion.
		stored, _, err := data.loadReplica(ctx, key.ID)
		if err != nil {
			return err
		}
		covered, err := stored.Contains(update)
		if err != nil || covered {
			return err
		}
		change := Mutation{Space: key.Space, ID: key.ID, Key: "yjs/" + digest(string(update)), Payload: update}
		return data.writeMutation(ctx, change)
	})
}

func (data *State) Load(ctx context.Context, key realtime.Key) ([]byte, error) {
	var raw []byte
	err := data.InTx(ctx, func(ctx context.Context) error {
		var exists bool
		if err := data.One(ctx, gen.QueryStmtSync, key.ID, key.Space).Scan(&exists); err != nil || !exists {
			return gen.ErrSourceNotFound
		}
		r, _, err := data.loadReplica(ctx, key.ID)
		if err != nil {
			return err
		}
		raw, err = r.Checkpoint()
		return err
	})
	return raw, err
}

// A successful write does not authorize sending the Yjs checkpoint after
// removal, upstream access suspension or logout.
func (work *Workspace) checkRoomResult(ctx context.Context, space, id string) error {
	if err := boundRoom(ctx, space, id); err != nil {
		return err
	}
	return work.recheck(ctx, space)
}
