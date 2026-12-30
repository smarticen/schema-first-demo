package integration

import (
	"net/http"
	"strings"
	"testing"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/uuid"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	space "example.com/wiki/internal/biz/contracts/space"
)

func TestFolderBoundAgent(t *testing.T) {
	l, _, owner, _ := newLiveTest(t)
	folder, err := l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{Kind: "folder", Title: "客服案例"}, false, nil)
	checkCall(t, err)
	issued, err := l.work.IssueAgentToken(l.ctx, &space.IssueAgentTokenRequest{Label: "支持组", SpaceId: l.space, FolderId: folder, Scopes: []string{"case:create", "case:update", "case:append"}})
	checkCall(t, err)
	bearer := http.Header{"Authorization": {"Bearer " + issued.Token}}
	req := &pb.WriteCaseRequest{FolderId: folder, SpaceId: l.space, System: "support", CaseId: "S-4", EventId: "first", Action: "create", Title: "打印故障",
		Context: "印刷页面错位", Solution: "检查装订线", Evidence: []string{"售后记录 029"}}
	write := func() (*pb.WriteCaseResponse, error) {
		header := bearer.Clone()
		return l.client.WriteCase(l.ctx, req, khttp.Header(&header))
	}
	if _, err = write(); err == nil {
		t.Fatal("unconfirmed solution accepted")
	}
	req.Confirmed = true
	first, err := write()
	checkCall(t, err)
	replay, err := write()
	checkCall(t, err)
	if first.Version == "" || replay.Id != first.Id || replay.Version != first.Version || !replay.Replayed {
		t.Fatal(first, replay)
	}
	req.Solution = "请检查纸张规格"
	if _, err = write(); err == nil {
		t.Fatal("mutated event accepted")
	}
	req.EventId, req.Action, req.BaseVersion = "second", "append", first.Version
	second, err := write()
	checkCall(t, err)
	if second.Id != first.Id || second.Version == first.Version {
		t.Fatal(second)
	}
	snap, err := l.work.Read(l.ctx, l.space, first.Id, "")
	checkCall(t, err)
	if !strings.Contains(snap.Content, "纸张") || !strings.Contains(snap.Content, "装订线") {
		t.Fatal(snap.Content)
	}
	_, err = l.work.ApplyChanges(l.ctx, biz.Mutation{Space: l.space, ID: first.Id, Peer: biz.Presence{Client: "editor"}, Key: "correction", Payload: document.New().Append("人工修订")})
	checkCall(t, err)
	req.EventId, req.Action, req.BaseVersion = "third", "update", second.Version
	conflict, err := write()
	checkCall(t, err)
	if !conflict.Conflict || conflict.Version != second.Version {
		t.Fatal("dirty draft must conflict without advancing the complete version", conflict)
	}
	req.Action = "append"
	appendConflict, err := write()
	checkCall(t, err)
	if !appendConflict.Conflict || appendConflict.Version != second.Version {
		t.Fatal("appended to a draft")
	}
	snap, err = l.work.Read(l.ctx, l.space, first.Id, "")
	checkCall(t, err)
	if strings.Contains(snap.Content, "人工修订") || snap.Cursor != second.Version {
		t.Fatal("draft became agent baseline")
	}
	l.id = first.Id
	published, err := l.complete(owner, l.persisted(owner))
	checkCall(t, err)
	req.Action = "update"
	conflict, err = write()
	checkCall(t, err)
	if !conflict.Conflict || conflict.Version != published.Version {
		t.Fatal("agent used an obsolete complete version")
	}
	snap, err = l.work.Read(l.ctx, l.space, l.id, "")
	checkCall(t, err)
	if !strings.Contains(snap.Content, "人工修订") || snap.Cursor != published.Version {
		t.Fatal("lost human correction")
	}
	req.BaseVersion = conflict.Version
	final, err := write()
	checkCall(t, err)
	if final.Conflict || final.Version == conflict.Version {
		t.Fatal(final)
	}
	l.checkHTTP("GET", "/v1/spaces/"+l.space+"/directory", "", owner, issued.Token, 403)
	_, err = l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{ID: first.Id, Title: "移出目录"}, false, nil)
	checkCall(t, err)
	if _, err = write(); err == nil {
		t.Fatal("replay outside granted folder")
	}
	_, err = l.work.RevokeAgentToken(l.ctx, &space.RevokeAgentTokenRequest{SpaceId: l.space, TokenId: issued.TokenId})
	checkCall(t, err)
	if _, err = write(); err == nil {
		t.Fatal("revoked case token worked")
	}
}

func TestSpacesAndPendingInvitations(t *testing.T) {
	l, store, owner, editor := newLiveTest(t)
	member := func(token string) biz.Account {
		actor, err := l.work.Session(l.ctx, token)
		checkCall(t, err)
		return actor
	}
	ctx := biz.WithUser(l.ctx, member(owner))
	other := biz.WithUser(l.ctx, member(editor))
	home, err := l.work.MySpaces(ctx, &space.MySpacesRequest{})
	checkCall(t, err)
	if len(home.Spaces) != 1 || !home.Spaces[0].Personal || home.Spaces[0].Members != 2 {
		t.Fatal(home)
	}
	if err = store.deleteSpace(ctx, uuid.MustParse(l.space)); err == nil {
		t.Fatal("personal space deleted")
	}
	if err = l.work.Manage(ctx, l.space, "transfer", biz.Member{Email: member(editor).Email}); err == nil {
		t.Fatal("personal space reassigned")
	}
	theirs, err := l.work.MySpaces(other, &space.MySpacesRequest{})
	checkCall(t, err)
	if !theirs.Spaces[0].Personal || theirs.Spaces[0].Id == l.space {
		t.Fatal(theirs)
	}
	spaceID := theirs.Spaces[0].Id
	id, _, err := l.work.Invite(other, spaceID, member(owner).Email, "viewer")
	checkCall(t, err)
	home, err = l.work.MySpaces(ctx, &space.MySpacesRequest{})
	checkCall(t, err)
	if len(home.Spaces) != 1 || len(home.Invitations) != 1 || home.Invitations[0].InvitedBy != "Bob" {
		t.Fatal(home)
	}
	req := &space.AcceptInvitationRequest{InvitationId: id}
	if _, err = l.work.AcceptInvitation(other, req); err == nil {
		t.Fatal("inviter accepted own invitation")
	}
	_, err = l.work.AcceptInvitation(ctx, req)
	checkCall(t, err)
	if replay, err := l.work.AcceptInvitation(ctx, req); err != nil || replay.SpaceId != spaceID || replay.Role != "viewer" {
		t.Fatal("lost invitation receipt", replay, err)
	}
	home, err = l.work.MySpaces(ctx, &space.MySpacesRequest{})
	checkCall(t, err)
	if len(home.Spaces) != 2 || len(home.Invitations) != 0 || home.Spaces[1].Role != "viewer" {
		t.Fatal(home)
	}
}
