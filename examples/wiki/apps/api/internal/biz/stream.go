package biz

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"example.com/wiki/api/space/v1/rbac"
	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	"example.com/wiki/internal/document"
	"example.com/wiki/internal/realtime"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Yjs clients use a standard room. This RPC discovers the path and proves
// persistence, which the provider's initial "sync" event does not imply.
func (work *Workspace) DocumentStatus(ctx context.Context, req *wiki.DocumentStatusRequest) (*wiki.DocumentStatusResponse, error) {
	key, err := documentRoom(ctx, req.SpaceId, req.Id)
	if err != nil {
		return nil, err
	}
	out := &wiki.DocumentStatusResponse{ServerPath: strings.TrimSuffix(domain.CollaborationPrefix, "/"), Room: key.Room(), SupportsBlockOrder: true}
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
func roomRole(ctx context.Context, db domain.Statements, session, space, id string) (string, int64, error) {
	access, err := ops.ItemID(id).ID(space).LiveAccess(ctx, db.Q(ctx), session)
	if err != nil || access.ID <= 0 || !rbac.HasPermission(access.Role, "wiki:read") {
		return "", 0, Denied()
	}
	return access.Role, access.ID, nil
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
			if found, queryErr := ops.SpaceID(space).CanEditDocument(ctx, work.store.Q(ctx), id); queryErr == nil && !found {
				return nil, domain.ErrSourceNotFound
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
		if exists, err := ops.SpaceID(key.Space).CanEditDocument(ctx, data.Q(ctx), key.ID); err != nil || !exists {
			return domain.ErrSourceNotFound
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
func (work *Workspace) CheckRoomDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	space, id := field(request, "space_id"), field(request, "id")
	if err := boundRoom(ctx, space, id); err != nil {
		return err
	}
	return work.recheck(ctx, space)
}
