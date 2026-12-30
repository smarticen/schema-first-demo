package biz

import (
	"context"
	"database/sql"
	"maps"

	gen "example.com/wiki/internal/biz"
	space "example.com/wiki/internal/biz/contracts/space"
)

// Requests spanning multiple spaces carry only this account's membership
// lifetimes. A document edit, refresh or another person's change of role
// must not invalidate an otherwise authorized home page.
type homeRead struct {
	admitted map[string]int64
	visible  map[string]int64
	invited  map[string]int64
}

func (work *Workspace) authorizeAccount(ctx context.Context, method, id, session string) (context.Context, error) {
	account := grant{id: id, role: accountRole, session: session}
	switch method {
	case "ListSpaces", "MySpaces":
		memberships, err := work.accountMemberships(ctx)
		if err != nil {
			return nil, err
		}
		account.home = &homeRead{admitted: memberships}
	case "AcceptInvitation":
		account.home = &homeRead{}
	}
	return context.WithValue(ctx, grantKey{}, account), nil
}

func (work *Workspace) accountMemberships(ctx context.Context) (map[string]int64, error) {
	grants := make(map[string]int64)
	err := each(ctx, work.store, gen.QueryAccountMemberships, func(row *sql.Rows) error {
		var id string
		var lifetime int64
		if err := row.Scan(&id, &lifetime); err != nil {
			return err
		}
		if id == "" || lifetime <= 0 {
			return Denied()
		}
		grants[id] = lifetime
		return nil
	}, User(ctx).Email)
	return grants, err
}

// Capture the IDs actually read as well as the membership at admission.
// A temporary grant created and withdrawn between two lists must not let
// a row through simply because both outer snapshots omit that space.
func bindHomeRead(ctx context.Context, ids []string, invitations []*space.SpaceInvitation) error {
	g, request := ctx.Value(grantKey{}).(grant)
	if !request {
		return nil
	}
	if g.home == nil || g.home.admitted == nil {
		return Denied()
	}
	visible := make(map[string]int64, len(ids))
	for _, id := range ids {
		if g.home.admitted[id] == 0 {
			return Denied()
		}
		visible[id] = g.home.admitted[id]
	}
	g.home.visible = visible
	if len(invitations) > 0 {
		g.home.invited = make(map[string]int64, len(invitations))
		for _, invite := range invitations {
			g.home.invited[invite.Id] = invite.Expires
		}
	}
	return nil
}

func (work *Workspace) ListSpaces(ctx context.Context, opts ...gen.ListOption) ([]*gen.Space, error) {
	if User(ctx).Email == "" || gen.VisibleSpaces(ctx) != User(ctx).Email {
		return nil, LoginRequired()
	}
	items, err := work.spaces.ListSpaces(ctx, opts...)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID.String()
	}
	if err := bindHomeRead(ctx, ids, nil); err != nil {
		return nil, err
	}
	return items, nil
}

// A role or cookie acquired later cannot replace the original caller.
func (work *Workspace) activeAccount(ctx context.Context) error {
	g, request := ctx.Value(grantKey{}).(grant)
	if !request {
		return nil
	}
	if g.space != "" || g.role != accountRole || g.session == "" {
		return Denied()
	}
	account, err := work.store.Session(ctx, g.session)
	if err != nil || account.principalID() != g.id || account.Email != User(ctx).Email {
		return Denied()
	}
	return nil
}

func (work *Workspace) checkHomeRead(ctx context.Context, h *homeRead) error {
	if h == nil || h.visible == nil {
		return Denied()
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.activeAccount(ctx); err != nil {
			return err
		}
		current, err := work.accountMemberships(ctx)
		if err != nil {
			return err
		}
		for id, lifetime := range h.visible {
			if current[id] != lifetime {
				return Denied()
			}
		}
		if len(h.invited) == 0 {
			return nil
		}
		return work.checkInvitations(ctx, h.invited)
	})
}

func (work *Workspace) checkInvitations(ctx context.Context, expected map[string]int64) error {
	pending := maps.Clone(expected)
	err := each(ctx, work.store, gen.QueryInvitationsFor, func(row *sql.Rows) error {
		var item space.SpaceInvitation
		if err := scanInvitation(row, &item); err != nil {
			return err
		}
		if expires, ok := pending[item.Id]; ok && item.Expires == expires {
			delete(pending, item.Id)
		}
		return nil
	}, User(ctx).Email)
	if err != nil {
		return err
	}
	if len(pending) != 0 {
		return invalid("邀请已更新，请重新加载我的空间")
	}
	return nil
}

func scanInvitation(row *sql.Rows, item *space.SpaceInvitation) error {
	return row.Scan(&item.Id, &item.Name, &item.InvitedBy, &item.Role, &item.Expires)
}

func (work *Workspace) acceptDigest(ctx context.Context, key string) (string, string, error) {
	var id, role string
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.activeAccount(ctx); err != nil {
			return err
		}
		var err error
		id, role, err = work.store.Accept(ctx, key)
		g, request := ctx.Value(grantKey{}).(grant)
		if err != nil || !request {
			return err
		}
		current, err := work.accountMemberships(ctx)
		if err != nil || g.home == nil || current[id] <= 0 {
			return Denied()
		}
		g.home.visible = map[string]int64{id: current[id]}
		return nil
	})
	return id, role, err
}
