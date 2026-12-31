package biz

import (
	"context"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	space "example.com/wiki/internal/domain/contracts/space"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
	"google.golang.org/protobuf/reflect/protoreflect"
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
	rows, err := work.store.Q(ctx).AccountMemberships(ctx, User(ctx).Email)
	if err != nil {
		return nil, err
	}
	grants := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.SpaceID == "" || row.ID <= 0 {
			return nil, Denied()
		}
		grants[row.SpaceID] = row.ID
	}
	return grants, nil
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
	if !lo.EveryBy(ids, func(id string) bool { return g.home.admitted[id] > 0 }) {
		return Denied()
	}
	g.home.visible = lo.PickByKeys(g.home.admitted, ids)
	if len(invitations) > 0 {
		g.home.invited = lo.Associate(invitations, func(i *space.SpaceInvitation) (string, int64) { return i.Id, i.Expires })
	}
	return nil
}

func (work *Workspace) BeforeListSpaces(ctx context.Context, _ *aipquery.ListOptions) (context.Context, error) {
	if User(ctx).Email == "" || domain.VisibleSpaces(ctx) != User(ctx).Email {
		return nil, LoginRequired()
	}
	return ctx, nil
}

func (work *Workspace) AfterListSpaces(ctx context.Context, items []*domain.Space) error {
	ids := lo.Map(items, func(item *domain.Space, _ int) string { return item.ID.String() })
	return bindHomeRead(ctx, ids, nil)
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
	return requireAccess(err == nil && account.principalID() == g.id && account.Email == User(ctx).Email)
}

func (work *Workspace) withAccount(ctx context.Context, action func(context.Context) error) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.activeAccount(ctx); err != nil {
			return err
		}
		return action(ctx)
	})
}

func (work *Workspace) CheckHomeDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	g, ok := ctx.Value(grantKey{}).(grant)
	if !ok || g.space != "" {
		return nil
	}
	h := g.home
	if h == nil || h.visible == nil {
		return Denied()
	}
	return work.withAccount(ctx, func(ctx context.Context) error {
		current, err := work.accountMemberships(ctx)
		if err != nil {
			return err
		}
		if !containsEntries(current, h.visible) {
			return Denied()
		}
		if len(h.invited) == 0 {
			return nil
		}
		rows, err := work.store.Q(ctx).InvitationsFor(ctx, User(ctx).Email)
		if err != nil {
			return err
		}
		pending := lo.Associate(rows, func(i queries.InvitationsForRow) (string, int64) { return i.ID, i.Expires })
		if !containsEntries(pending, h.invited) {
			return invalid("邀请已更新，请重新加载我的空间")
		}
		return nil
	})
}

// Additional rows are harmless. Every delivered value must still exist.
func containsEntries[V comparable](current, expected map[string]V) bool {
	for id, value := range expected {
		if v, ok := current[id]; !ok || v != value {
			return false
		}
	}
	return true
}

func (work *Workspace) acceptDigest(ctx context.Context, key string) (string, string, error) {
	var id, role string
	err := work.withAccount(ctx, func(ctx context.Context) error {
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
