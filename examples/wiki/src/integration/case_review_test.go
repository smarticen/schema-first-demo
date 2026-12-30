package integration

import (
	"net/http"
	"strings"
	"testing"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	space "example.com/wiki/internal/biz/contracts/space"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

type proposalDesk struct {
	caseWriter
	storage                *fixture
	owner, editor, tokenID string
}

func newProposalDesk(t *testing.T) proposalDesk {
	t.Helper()
	l, f, owner, editor := newLiveTest(t)
	folder, err := l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{Kind: "folder", Title: "客服材料"}, false, nil)
	checkCall(t, err)
	req := &space.IssueAgentTokenRequest{SpaceId: l.space, FolderId: folder, Label: "答疑助手", Scopes: []string{"case:review"}}
	if _, err := l.work.IssueAgentToken(l.ctx, req); err == nil {
		t.Fatal("granted review without any allowed operation")
	}
	req.Scopes = append(req.Scopes, "case:create", "case:append")
	g, err := l.work.IssueAgentToken(l.ctx, req)
	checkCall(t, err)
	return proposalDesk{caseWriter{l, folder, g.Token}, f, owner, editor, g.TokenId}
}

func reviewHeader(session string) khttp.CallOption {
	h := http.Header{"Cookie": {"wiki_session=" + session}}
	return khttp.Header(&h)
}
func (d proposalDesk) inbox() []*pb.CaseReview {
	d.Helper()
	list, err := d.client.ListCaseReviews(d.ctx, &pb.ListCaseReviewsRequest{SpaceId: d.space}, reviewHeader(d.owner))
	checkCall(d.T, err)
	return list.Items
}
func (d proposalDesk) decide(item *pb.CaseReview, session string, approve bool) error {
	_, err := d.client.ReviewCase(d.ctx, &pb.ReviewCaseRequest{SpaceId: d.space, Id: item.Id, Tag: item.Tag, Approve: approve}, reviewHeader(session))
	return err
}
func (d proposalDesk) countRows(sql string, want int) {
	d.Helper()
	var got int
	checkCall(d.T, d.storage.db.QueryRowContext(d.ctx, sql).Scan(&got))
	if got != want {
		d.Fatalf("got %d, want %d for %s", got, want, sql)
	}
}
func (d proposalDesk) offer(req *pb.WriteCaseRequest) *pb.CaseReview {
	d.Helper()
	out, err := d.submit(req)
	checkCall(d.T, err)
	if !out.Pending || out.Declined || out.ReviewId == "" || out.Id != "" || out.Version != "" {
		d.Fatal("proposal saved before review", out)
	}
	list := d.inbox()
	if len(list) != 1 || list[0].Id != out.ReviewId || list[0].Stale || list[0].Proposal.GetSolution() != req.Solution || list[0].Folder != "客服材料" || list[0].Agent != "答疑助手" {
		d.Fatal("proposal unexpectedly unavailable", list)
	}
	return list[0]
}

func TestCaseReviewNeedsIndependentApproval(t *testing.T) {
	d := newProposalDesk(t)
	r := d.request("结案记录", "业务原件 A1")
	r.Context = "停水通知"
	// Even a true assertion from a proposal-only token is not an approval.
	item := d.offer(r)
	d.countRows("SELECT COUNT(*) FROM case_documents", 0)
	d.countRows("SELECT COUNT(*) FROM library_items WHERE title='结案记录'", 0)
	d.countRows("SELECT COUNT(*) FROM source_versions WHERE content LIKE '%停水通知%'", 0)
	again, err := d.submit(r)
	checkCall(t, err)
	if !again.Replayed || again.ReviewId != item.Id || !again.Pending {
		t.Fatal(again)
	}
	r.Solution = "伪造的替代方案"
	if _, err := d.submit(r); err == nil {
		t.Fatal("proposal accepted changed payload")
	}
	r.Solution = item.Proposal.Solution
	other, err := d.work.IssueAgentToken(d.ctx, &space.IssueAgentTokenRequest{SpaceId: d.space, FolderId: d.folder, Label: "外部核实系统", Scopes: []string{"case:create"}})
	checkCall(t, err)
	if _, err := (caseWriter{d.liveTest, d.folder, other.Token}).submit(r); err == nil {
		t.Fatal("external path took over a pending event")
	}
	if d.decide(item, d.editor, true) == nil {
		t.Fatal("non administrator approved")
	}
	d.checkHTTP("GET", "/v1/spaces/"+d.space+"/case-reviews", "", d.editor, "", 403)
	d.checkHTTP("GET", "/v1/spaces/"+d.space+"/case-reviews", "", "", d.token, 403)
	wrong := &pb.CaseReview{Id: item.Id, Tag: strings.Repeat("0", 64)}
	if d.decide(wrong, d.owner, true) == nil {
		t.Fatal("changed review tag accepted")
	}
	checkCall(t, d.storage.exec(d.ctx, `CREATE TRIGGER refuse_approval BEFORE UPDATE ON case_reviews WHEN NEW.decision='approved' BEGIN SELECT RAISE(ABORT,'no approval receipt'); END`))
	if d.decide(item, d.owner, true) == nil {
		t.Fatal("mutation committed without receipt")
	}
	d.countRows("SELECT COUNT(*) FROM case_documents", 0)
	d.countRows("SELECT COUNT(*) FROM case_events", 0)
	checkCall(t, d.storage.exec(d.ctx, "DROP TRIGGER refuse_approval"))
	checkCall(t, d.decide(item, d.owner, true))
	if d.decide(item, d.owner, true) == nil || len(d.inbox()) != 0 {
		t.Fatal("double approval")
	}
	d.countRows("SELECT COUNT(*) FROM case_reviews WHERE payload='' AND decision='approved' AND reviewer='a@example.org'", 1)
	saved, err := d.submit(r)
	checkCall(t, err)
	if saved.Id == "" || saved.Version == "" || !saved.Replayed || saved.Pending {
		t.Fatal(saved)
	}
	snap, err := d.work.Read(d.ctx, d.space, saved.Id, "")
	checkCall(t, err)
	if !strings.Contains(snap.Content, r.Solution) || snap.Attributes["@case"] != "true" {
		t.Fatal("review changed the proposal or promoted its evidence")
	}
	d.countRows("SELECT COUNT(*) FROM case_events", 1)
	r.Action, r.EventId, r.BaseVersion, r.Confirmed = "append", "second", saved.Version, false
	item = d.offer(r)
	_, err = d.work.ApplyChanges(d.ctx, biz.Mutation{Space: d.space, ID: saved.Id, Peer: biz.Presence{Client: "human"}, Key: "manual", Payload: document.New().Append("协作批注")})
	checkCall(t, err)
	if d.decide(item, d.owner, true) == nil {
		t.Fatal("approved over a live draft")
	}
	left := d.inbox()
	if len(left) != 1 || !left[0].Stale || left[0].Proposal != nil || left[0].Agent != "" {
		t.Fatal(left)
	}
	res, err := d.submit(r)
	checkCall(t, err)
	if !res.Pending || !res.Replayed || res.Conflict || res.ReviewId != item.Id {
		t.Fatal("draft hid a pending receipt", res)
	}
	r.Solution += " changed"
	if _, err = d.submit(r); err == nil {
		t.Fatal("dirty draft masked a duplicate event with differing content")
	}
	r.Solution = item.Proposal.Solution
	checkCall(t, d.decide(item, d.owner, false))
	res, err = d.submit(r)
	checkCall(t, err)
	if !res.Declined || !res.Replayed || res.Conflict || res.ReviewId != item.Id {
		t.Fatal("draft hid a declined receipt", res)
	}
	d.countRows("SELECT COUNT(*) FROM case_events", 1)
}

func TestCaseReviewDeliveryAndRevocation(t *testing.T) {
	d := newProposalDesk(t)
	r := d.request("先核实", "外部记录 131")
	r.Confirmed = false
	item := d.offer(r)
	checkCall(t, d.decide(item, d.owner, false))
	res, err := d.submit(r)
	checkCall(t, err)
	if !res.Replayed || !res.Declined || res.Pending || res.ReviewId != item.Id {
		t.Fatal(res)
	}
	r.EventId = "second"
	item = d.offer(r)
	rpc := &pb.ListCaseReviewsRequest{SpaceId: d.space}
	admin, err := d.work.Authenticate(d.ctx, rpc.ProtoReflect(), d.owner, "")
	checkCall(t, err)
	seen, err := d.work.ListCaseReviews(admin, &wiki.ListCaseReviewsRequest{SpaceId: d.space})
	checkCall(t, err)
	if len(seen.Items) != 1 || seen.Items[0].Id != item.Id {
		t.Fatal(seen)
	}
	checkCall(t, d.work.CheckDelivery(admin, rpc.ProtoReflect()))
	_, err = d.work.RevokeAgentToken(d.ctx, &space.RevokeAgentTokenRequest{SpaceId: d.space, TokenId: d.tokenID})
	checkCall(t, err)
	if d.work.CheckDelivery(admin, rpc.ProtoReflect()) == nil || d.decide(item, d.owner, true) == nil {
		t.Fatal("revoked material reached delivery or approval")
	}
	d.countRows("SELECT COUNT(*) FROM case_reviews WHERE payload<>''", 0)
	d.countRows("SELECT COUNT(*) FROM case_events", 0)
	if len(d.inbox()) != 0 {
		t.Fatal("revoked proposal remained in inbox")
	}
}

func TestCaseReviewReceiptTracksCurrentParent(t *testing.T) {
	d := newProposalDesk(t)
	r := d.request("核查当前目录", "外部原件 41")
	create := d.offer(r)
	checkCall(t, d.decide(create, d.owner, true))
	saved, err := d.submit(r)
	checkCall(t, err)
	r.Action, r.EventId, r.BaseVersion = "append", "followup", saved.Version
	req := &wiki.WriteCaseRequest{
		SpaceId: r.SpaceId, FolderId: r.FolderId, System: r.System, CaseId: r.CaseId, EventId: r.EventId,
		Action: r.Action, BaseVersion: r.BaseVersion, Title: r.Title, Solution: r.Solution, Evidence: r.Evidence, Confirmed: r.Confirmed,
	}
	agent, err := d.work.Authenticate(d.ctx, r.ProtoReflect(), "", "Bearer "+d.token)
	checkCall(t, err)
	handle, err := d.work.WriteCase(agent, req)
	checkCall(t, err)
	if !handle.Pending || handle.Id != "" || handle.Version != "" {
		t.Fatal(handle)
	}
	checkCall(t, d.work.CheckDelivery(agent, r.ProtoReflect()))
	_, err = d.storage.db.ExecContext(d.ctx, "UPDATE library_items SET parent='' WHERE id=? AND space_id=?", saved.Id, d.space)
	checkCall(t, err)
	if d.work.CheckDelivery(agent, r.ProtoReflect()) == nil {
		t.Fatal("receipt left the granted folder")
	}
	if _, err = d.submit(r); err == nil {
		t.Fatal("pending receipt followed a document into another folder")
	}
	items := d.inbox()
	if len(items) != 1 || !items[0].Stale || items[0].Proposal != nil {
		t.Fatal("the old folder still discloses the proposal", items)
	}
}
