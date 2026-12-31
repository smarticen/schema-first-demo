package integration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"testing"

	pbspace "example.com/wiki/api/space/v1"
	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	space "example.com/wiki/internal/biz/contracts/space"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	"google.golang.org/protobuf/proto"
)

func (s scenario) editorSession() (context.Context, string, string) {
	s.Helper()
	ctx := s.editorContext()
	email := biz.User(ctx).Email
	token := rand.Text()
	session := fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
	_, err := s.db.ExecContext(ctx, "INSERT INTO accounts(email,name,verifier) VALUES(?,'编辑者','unused')", email)
	checkCall(s.T, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO sessions VALUES(?,?,unixepoch()+600)", session, email)
	checkCall(s.T, err)
	return ctx, token, session
}

// Change membership entirely between two checks. There is no interval
// where a polling socket could observe a denial, even with a very fast poll.
func TestLiveMembershipEpoch(t *testing.T) {
	s := example(t)
	ctx, token, session := s.editorSession()
	email := biz.User(ctx).Email
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: "交接记录"}, false, nil)
	checkCall(t, err)
	key := realtime.Key{Space: s.space, ID: id}
	grant := func() realtime.Grant {
		t.Helper()
		g, err := s.Access(ctx, key, session)
		checkCall(t, err)
		return g
	}
	marker := func(cookie string) string {
		t.Helper()
		req := &pb.DocumentStatusRequest{SpaceId: s.space, Id: id}
		response, err := s.work.DocumentStatus(s.accountRequest(cookie, req), &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
		checkCall(t, err)
		if response.GrantId == "" || response.GrantId == cookie || response.GrantId == session || response.GrantId == email {
			t.Fatal("invalid public membership marker")
		}
		return response.GrantId
	}
	otherCookie := rand.Text()
	otherSession := fmt.Sprintf("%x", sha256.Sum256([]byte(otherCookie)))
	_, err = s.db.ExecContext(ctx, "INSERT INTO sessions VALUES(?,?,unixepoch()+600)", otherSession, email)
	checkCall(t, err)
	old := grant()
	first := marker(token)
	if first != marker(otherCookie) {
		t.Fatal("a second login changed the same personal grant")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,'another@example.org','viewer')", s.space)
	checkCall(t, err)
	if !old.Editable || old != grant() || marker(token) != first {
		t.Fatal("another member invalidated the active editor")
	}
	req := (&pb.SyncDocumentRequest{SpaceId: s.space, Id: id}).ProtoReflect()
	stale, err := s.work.Authenticate(t.Context(), req, token, "")
	checkCall(t, err)
	click := s.observed(id)
	_, err = s.db.ExecContext(ctx, "DELETE FROM members WHERE space_id=? AND email=?", s.space, email)
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,?,'editor')", s.space, email)
	checkCall(t, err)
	fresh := grant()
	if old == fresh || !fresh.Editable || marker(token) == first {
		t.Fatal("a rejoin reused the revoked membership")
	}
	update := document.New().Append("新的正文")
	if s.Commit(ctx, key, session, old, update) == nil || checkDelivery(s.work, stale, req) == nil {
		t.Fatal("the former membership could still send or receive a Yjs update")
	}
	checkCall(t, s.Commit(ctx, key, session, fresh, update))
	pending := s.observed(id)
	if pending.Sequence != click.Sequence+1 {
		t.Fatal("the rejected write changed the draft")
	}
	if _, err = s.work.SaveCompleteDocument(stale, pending); err == nil {
		t.Fatal("old request committed after same-role rejoin")
	}
	s.checkLiveDelivery(token, id)
}

func (s scenario) checkLiveDelivery(token, id string) {
	s.Helper()
	ctx := s.Context()
	req := (&pb.SyncDocumentRequest{SpaceId: s.space, Id: id}).ProtoReflect()
	fresh, err := s.work.Authenticate(ctx, req, token, "")
	checkCall(s.T, err)
	checkCall(s.T, checkDelivery(s.work, fresh, req))
	_, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: id}, true, nil)
	checkCall(s.T, err)
	if checkDelivery(s.work, fresh, req) == nil {
		s.Fatal("a late response disclosed the deleted draft")
	}
	_, err = s.db.ExecContext(ctx, "UPDATE members SET role='viewer' WHERE space_id=? AND email=?", s.space, biz.User(fresh).Email)
	checkCall(s.T, err)
	if _, err = s.work.UploadDocument(s.editorContext(), &wiki.UploadDocumentRequest{
		SpaceId: s.space, Filename: "只读.md", Content: []byte("只读成员不能提交新文件"),
	}); err == nil {
		s.Fatal("file save did not recheck editing rights")
	}
}

func TestLiveDocumentGrantSurvivesUnrelatedMembership(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	create := func(title string) string {
		t.Helper()
		id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: title}, false, nil)
		checkCall(t, err)
		return id
	}
	id, other := create("观测"), create("另一间教室")
	status := &pb.DocumentStatusRequest{SpaceId: s.space, Id: id}
	sync := &pb.SyncDocumentRequest{SpaceId: s.space, Id: id}
	save := &pb.SaveCompleteDocumentRequest{SpaceId: s.space, Id: id}
	read, edit, finish := s.accountRequest(token, status), s.accountRequest(token, sync), s.accountRequest(token, save)
	checkRoomDelivery := func(allowed bool) {
		t.Helper()
		for req, actor := range map[proto.Message]context.Context{status: read, sync: edit, save: finish} {
			err := checkDelivery(s.work, actor, req.ProtoReflect())
			if (err == nil) != allowed {
				t.Fatalf("unexpected %T delivery, allowed=%t err=%v", req, allowed, err)
			}
		}
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,'another@example.org','viewer')", s.space)
	checkCall(t, err)
	checkRoomDelivery(true)
	// Each request remains bound to its room, even if the same user also
	// has edit permission on the second document.
	if _, err := s.work.DocumentStatus(read, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: other}); err == nil {
		t.Fatal("observed a different document on the same space grant")
	}
	update := &wiki.SyncDocumentRequest{SpaceId: s.space, Id: other, Mutation: "typed", Payload: document.New().Append("今日读数"), Peer: &wiki.Collaborator{Client: "client"}}
	if _, err := s.work.SyncDocument(edit, update); err == nil {
		t.Fatal("edited a different document on an admitted request")
	}
	update.Id = id
	_, err = s.work.SyncDocument(edit, update)
	checkCall(t, err)
	_, err = s.work.DocumentStatus(read, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(t, err)
	_, err = s.work.SaveCompleteDocument(finish, s.observed(id))
	checkCall(t, err)
	checkRoomDelivery(true)
	for _, role := range []string{"viewer", "editor"} {
		_, err := s.db.ExecContext(ctx, "UPDATE members SET role=? WHERE space_id=? AND email=?", role, s.space, biz.User(ctx).Email)
		checkCall(t, err)
		checkRoomDelivery(false)
	}
	if _, err := s.work.SaveCompleteDocument(finish, s.observed(id)); err == nil {
		t.Fatal("restoring the old role revived a stale save")
	}
	fresh := s.accountRequest(token, status)
	checkCall(t, checkDelivery(s.work, fresh, status.ProtoReflect()))
}

func TestCaseGrantRequiresCurrentAdministrator(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	folder, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "受控目录", Kind: "folder"}, false, nil)
	checkCall(t, err)
	req := &space.IssueAgentTokenRequest{SpaceId: s.space, FolderId: folder, Label: "客服", Scopes: []string{"case:create"}}
	denyIssue := func(actor context.Context) {
		t.Helper()
		if _, err := s.work.IssueAgentToken(actor, req); err == nil {
			t.Fatal("unauthorized folder grant")
		}
		if _, _, err := s.work.Issue(actor, s.space, "只读", []string{"wiki:read"}); err == nil {
			t.Fatal("unauthorized read grant")
		}
	}
	setRole := func(role string) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, "UPDATE members SET role=? WHERE space_id=? AND email=?", role, s.space, biz.User(ctx).Email)
		checkCall(t, err)
	}
	admin := func() context.Context {
		t.Helper()
		message := (&pbspace.IssueAgentTokenRequest{SpaceId: s.space}).ProtoReflect()
		current, err := s.work.Authenticate(t.Context(), message, token, "")
		checkCall(t, err)
		return current
	}
	denyIssue(ctx)
	setRole("admin")
	stale := admin()
	issued, err := s.work.IssueAgentToken(stale, req)
	checkCall(t, err)
	setRole("editor")
	setRole("admin")
	denyIssue(stale)
	revoke := &space.RevokeAgentTokenRequest{SpaceId: s.space, TokenId: issued.TokenId}
	if _, err = s.work.RevokeAgentToken(stale, revoke); err == nil {
		t.Fatal("old administrator grant survived demotion and restoration")
	}
	fresh := admin()
	tokens, err := s.work.ListAgentTokens(fresh, &space.ListAgentTokensRequest{SpaceId: s.space})
	checkCall(t, err)
	if len(tokens.Tokens) != 1 || tokens.Tokens[0].Id != issued.TokenId {
		t.Fatal("a rejected grant or revocation changed the token list")
	}
	_, err = s.work.RevokeAgentToken(fresh, revoke)
	checkCall(t, err)
}

func TestCaseReceiptStillRequiresFolderAndActorAtDelivery(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	setRole := func(role string) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, "UPDATE members SET role=? WHERE space_id=? AND email=?", role, s.space, biz.User(ctx).Email)
		checkCall(t, err)
	}
	setRole("admin")
	folder, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "folder", Title: "交接目录"}, false, nil)
	checkCall(t, err)
	issue := &pbspace.IssueAgentTokenRequest{SpaceId: s.space, FolderId: folder, Label: "复核", Scopes: []string{"case:create"}}
	admin := s.accountRequest(token, issue)
	grant, err := s.work.IssueAgentToken(admin, &space.IssueAgentTokenRequest{SpaceId: s.space, FolderId: folder, Label: issue.Label, Scopes: issue.Scopes})
	checkCall(t, err)
	checkCall(t, checkDelivery(s.work, admin, issue.ProtoReflect()))
	setRole("viewer")
	setRole("admin")
	if checkDelivery(s.work, admin, issue.ProtoReflect()) == nil {
		t.Fatal("issuer still received the credential after a role change")
	}
	req := &pb.WriteCaseRequest{SpaceId: s.space, FolderId: folder, System: "service", CaseId: "first", EventId: "checked", Action: "create"}
	submit := func() (context.Context, *wiki.WriteCaseResponse) {
		t.Helper()
		agent, err := s.work.Authenticate(s.Context(), req.ProtoReflect(), "", "Bearer "+grant.Token)
		checkCall(t, err)
		out, err := s.work.WriteCase(agent, &wiki.WriteCaseRequest{SpaceId: s.space, FolderId: folder, System: req.System, CaseId: req.CaseId, EventId: req.EventId, Action: req.Action, Title: "复核案例", Solution: "重新读数", Confirmed: true, Evidence: []string{"外部原始交接记录"}})
		checkCall(t, err)
		checkCall(t, checkDelivery(s.work, agent, req.ProtoReflect()))
		return agent, out
	}
	original, out := submit()
	other := &pb.WriteCaseRequest{SpaceId: s.space, FolderId: folder, System: req.System, CaseId: req.CaseId, EventId: "another", Action: req.Action}
	if checkDelivery(s.work, original, other.ProtoReflect()) == nil {
		t.Fatal("receipt reused for another event")
	}
	req.EventId = "conflicting-create"
	conflict, pending := submit()
	if !pending.Conflict || pending.Version != out.Version {
		t.Fatal("conflict did not report the observed revision")
	}
	if checkDelivery(s.work, conflict, other.ProtoReflect()) == nil {
		t.Fatal("conflict reused for another missing event")
	}
	req.EventId = "checked"
	move := func(parent string) {
		t.Helper()
		_, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: out.Id, Parent: parent, Title: "复核案例"}, false, nil)
		checkCall(t, err)
	}
	move("")
	if checkDelivery(s.work, original, req.ProtoReflect()) == nil {
		t.Fatal("receipt outlived the assigned folder")
	}
	move(folder)
	replay, out := submit()
	if !out.Replayed {
		t.Fatal("expected recorded event")
	}
	_, err = s.work.RevokeAgentToken(ctx, &space.RevokeAgentTokenRequest{SpaceId: s.space, TokenId: grant.TokenId})
	checkCall(t, err)
	if checkDelivery(s.work, replay, req.ProtoReflect()) == nil {
		t.Fatal("receipt outlived the credential")
	}
}

func TestCaseGrantAuditFailureRollsBackToken(t *testing.T) {
	s := example(t)
	ctx := t.Context()
	folder, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "folder", Title: "交接目录"}, false, nil)
	checkCall(t, err)
	checkCall(t, s.rejectWrite(ctx, "reject_grant", "INSERT", "audit_log", "NEW.action='agent.grant'", "grant audit unavailable"))
	req := &space.IssueAgentTokenRequest{SpaceId: s.space, FolderId: folder, Label: "交接", Scopes: []string{"case:create"}}
	issued, err := s.work.IssueAgentToken(ctx, req)
	if err == nil || issued.Token != "" || issued.TokenId != "" || issued.TokenPreview != "" {
		t.Fatal("failed grant exposed a credential")
	}
	var tokens, grants int
	checkCall(t, s.db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM agent_tokens),(SELECT COUNT(*) FROM case_grants)").Scan(&tokens, &grants))
	if tokens != 0 || grants != 0 {
		t.Fatalf("failed audit left %d tokens and %d folder grants", tokens, grants)
	}
	checkCall(t, s.dropTrigger(ctx, "reject_grant", "audit_log"))
	_, err = s.work.IssueAgentToken(ctx, req)
	checkCall(t, err)
}
