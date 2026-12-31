package integration

import (
	"context"
	"testing"

	pb "example.com/wiki/api/space/v1"
	"example.com/wiki/internal/domain"
	space "example.com/wiki/internal/domain/contracts/space"
	"example.com/wiki/internal/biz"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

func (s scenario) accountRequest(token string, req proto.Message) context.Context {
	s.Helper()
	ctx, err := s.work.Authenticate(s.Context(), req.ProtoReflect(), token, "")
	checkCall(s.T, err)
	return ctx
}

// Pause both list actions exactly between reading the data and handing the
// response to the transport. No scheduler or real-time delay is required.
func (s scenario) heldLists(token string) func(bool) {
	s.Helper()
	home, page := &pb.MySpacesRequest{}, &pb.ListSpacesRequest{}
	h, p := s.accountRequest(token, home), s.accountRequest(token, page)
	summary, err := s.work.MySpaces(h, &space.MySpacesRequest{})
	checkCall(s.T, err)
	rows, err := s.listSpaces(p, 10)
	checkCall(s.T, err)
	if len(summary.Spaces) == 0 || len(rows) == 0 {
		s.Fatal("test did not capture an authorized space")
	}
	return func(allowed bool) {
		s.Helper()
		for msg, ctx := range map[proto.Message]context.Context{home: h, page: p} {
			err := checkDelivery(s.work, ctx, msg.ProtoReflect())
			if (err == nil) != allowed {
				s.Fatalf("unexpected %T delivery, allowed=%t err=%v", msg, allowed, err)
			}
		}
	}
}

func TestStartingSessionCannotGrantMembership(t *testing.T) {
	s := example(t)
	ctx, existing, _ := s.editorSession()
	email := biz.User(ctx).Email
	digest := uuid.NewString()
	checkCall(t, s.StartSession(ctx, email, digest))
	next, err := s.Session(ctx, digest)
	checkCall(t, err)
	prior, err := s.work.Session(ctx, existing)
	checkCall(t, err)
	role, err := s.Role(ctx, s.space, email)
	checkCall(t, err)
	var memberships int
	checkCall(t, s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM members WHERE email=?", email).Scan(&memberships))
	if next.Email != email || prior.Email != email || role != "editor" || memberships != 1 {
		t.Fatalf("session changed access: role=%q memberships=%d", role, memberships)
	}
}

func TestHomeListsFollowOnlyThisAccountsGrant(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	email := biz.User(ctx).Email
	write := func(query string, args ...any) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, query, args...)
		checkCall(t, err)
	}
	before := s.heldLists(token)
	before(true)
	write("INSERT INTO members VALUES(?,'unrelated@example.org','viewer')", s.space)
	write("UPDATE publication_fences SET generation=generation+1,input_generation=input_generation+1 WHERE space_id=?", s.space)
	before(true)
	write("UPDATE members SET role='viewer' WHERE space_id=? AND email=?", s.space, email)
	write("UPDATE members SET role='editor' WHERE space_id=? AND email=?", s.space, email)
	before(false)
	rejoined := s.heldLists(token)
	write("DELETE FROM members WHERE space_id=? AND email=?", s.space, email)
	write("INSERT INTO members VALUES(?,?,'editor')", s.space, email)
	rejoined(false)
	fresh := s.heldLists(token)
	fresh(true)
	checkCall(t, s.work.Logout(ctx, token))
	fresh(false)
}

func TestHomeReadCannotIncludeAnInterveningMembership(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	h := s.accountRequest(token, &pb.MySpacesRequest{})
	p := s.accountRequest(token, &pb.ListSpacesRequest{})
	_, err := s.createSpace(ctx, &domain.Space{Name: "新分组", Slug: "later-home"})
	checkCall(t, err)
	if _, err := s.work.MySpaces(h, &space.MySpacesRequest{}); err == nil {
		t.Fatal("a space added after admission reached the original overview")
	}
	if _, err := s.listSpaces(p, 10); err == nil {
		t.Fatal("a space added after admission reached the original page")
	}
	s.heldLists(token)(true)
}

func (s scenario) inviteTeam() (context.Context, string) {
	s.Helper()
	owner := biz.WithUser(s.Context(), biz.Account{Email: "team-owner@example.org"})
	team, err := s.createSpace(owner, &domain.Space{Name: "受邀空间", Slug: "by-invitation"})
	checkCall(s.T, err)
	return owner, team.ID.String()
}

func TestHomeInvalidatedInvitationsNeverLeaveTheService(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	owner, id := s.inviteTeam()
	invite := func() string {
		t.Helper()
		key, _, err := s.work.Invite(owner, id, biz.User(ctx).Email, "viewer")
		checkCall(t, err)
		return key
	}
	for _, action := range []string{"cancel", "replace", "expire"} {
		key := invite()
		request := &pb.MySpacesRequest{}
		reading := s.accountRequest(token, request)
		reply, err := s.work.MySpaces(reading, &space.MySpacesRequest{})
		checkCall(t, err)
		if len(reply.Invitations) != 1 || reply.Invitations[0].Id != key {
			t.Fatal("invitation not captured")
		}
		checkCall(t, checkDelivery(s.work, reading, request.ProtoReflect()))
		switch action {
		case "cancel":
			checkCall(t, s.work.Manage(owner, id, "cancel", biz.Member{Invitation: key}))
		case "replace":
			invite()
		case "expire":
			_, err = s.db.ExecContext(ctx, "UPDATE invitations SET expires=unixepoch()-1 WHERE id=?", key)
			checkCall(t, err)
		}
		if checkDelivery(s.work, reading, request.ProtoReflect()) == nil {
			t.Fatalf("stale invitation delivered after %s", action)
		}
	}
}

func TestHomeAcceptanceRechecksSessionAndReceipt(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	owner, id := s.inviteTeam()
	member := biz.Member{Email: biz.User(ctx).Email, Role: "editor"}
	invite := func() string {
		t.Helper()
		key, _, err := s.work.Invite(owner, id, member.Email, member.Role)
		checkCall(t, err)
		return key
	}
	req := &pb.AcceptInvitationRequest{InvitationId: invite()}
	request := s.accountRequest(token, req)
	_, err := s.work.AcceptInvitation(request, &space.AcceptInvitationRequest{InvitationId: req.InvitationId})
	checkCall(t, err)
	checkCall(t, checkDelivery(s.work, request, req.ProtoReflect()))
	checkCall(t, s.work.Manage(owner, id, "remove", member))
	key := invite()
	_, err = s.work.AcceptInvitation(ctx, &space.AcceptInvitationRequest{InvitationId: key})
	checkCall(t, err)
	if checkDelivery(s.work, request, req.ProtoReflect()) == nil {
		t.Fatal("earlier receipt was delivered under the new membership")
	}
	checkCall(t, s.work.Manage(owner, id, "remove", member))
	key = invite()
	stale := s.accountRequest(token, &pb.AcceptInvitationRequest{InvitationId: key})
	checkCall(t, s.work.Logout(ctx, token))
	fresh := &space.AcceptInvitationRequest{InvitationId: key}
	if _, err := s.work.AcceptInvitation(stale, fresh); err == nil {
		t.Fatal("expired session could still accept a pending invitation")
	}
	_, err = s.work.AcceptInvitation(ctx, fresh)
	checkCall(t, err)
}

func TestHomeStaleOwnerCannotAmendSpace(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	email := biz.User(ctx).Email
	_, err := s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,'co-owner@example.org','owner')", s.space)
	checkCall(t, err)
	role := func(next string) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, "UPDATE members SET role=? WHERE space_id=? AND email=?", next, s.space, email)
		checkCall(t, err)
	}
	role("owner")
	manage := s.accountRequest(token, &pb.ManageMemberRequest{SpaceId: s.space})
	remove := s.accountRequest(token, &pb.DeleteSpaceRequest{Id: s.space})
	update := s.accountRequest(token, &pb.UpdateSpaceRequest{Space: &pb.Space{Id: s.space}})
	original, err := s.deps.Space.GetSpace(ctx, uuid.MustParse(s.space))
	checkCall(t, err)
	role("editor")
	role("owner")
	if s.work.Manage(manage, s.space, "remove", biz.Member{Email: "co-owner@example.org"}) == nil {
		t.Fatal("an old request removed an owner after regrant")
	}
	original.Name = "旧请求改名"
	if _, err := s.updateSpace(update, original); err == nil {
		t.Fatal("an old request changed the space after regrant")
	}
	if s.deleteSpace(remove, original.ID) == nil {
		t.Fatal("an old request deleted the space after regrant")
	}
}

func TestRosterProjectionPreservesInvitationPrivacy(t *testing.T) {
	s := example(t)
	editor, _, _ := s.editorSession()
	owner, id := s.inviteTeam()
	_, token, err := s.work.Invite(owner, id, biz.User(editor).Email, "editor")
	checkCall(t, err)
	_, _, err = s.work.Accept(editor, token)
	checkCall(t, err)
	const email = "pending@example.org"
	invitation, _, err := s.work.Invite(owner, id, email, "viewer")
	checkCall(t, err)
	for role, ctx := range map[string]context.Context{"owner": owner, "editor": editor} {
		result, err := s.work.ListMembers(ctx, &space.ListMembersRequest{SpaceId: id})
		checkCall(t, err)
		visible := false
		for _, member := range result.Members {
			if member.Email == email || member.InvitationId != "" {
				if member.Email != email || member.InvitationId != invitation || member.Role != "viewer" {
					t.Fatalf("invalid invitation for %s: %+v", role, member)
				}
				visible = true
			}
		}
		if result.Role != role || visible != (role == "owner") {
			t.Fatalf("role %s received %+v", role, result)
		}
	}
}
