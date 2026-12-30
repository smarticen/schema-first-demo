package integration

import (
	"bytes"
	"net/http"
	"testing"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	space "example.com/wiki/internal/biz/contracts/space"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// A permission review of an external branch must also cover the online
// documents that retell it. Keep the editor's draft for a successful
// reconfirmation, without delivering it in the interim.
func TestLiveSuspendedBranchHidesLibraryCopies(t *testing.T) {
	s := example(t)
	ctx, token, session := s.editorSession()
	_, animation := testAnimation(t)
	tree := &kmsTree{deniedPath: "2/child/page", code: http.StatusForbidden, animation: animation}
	tree.version.Store(1)
	remote := tenant(t, tree.serve)
	root := s.connect("confluence", remote.URL+"/wiki", "page:1")
	s.pullCount(root, 5)
	child, err := s.work.Read(ctx, s.space, s.remote(root)["page:4"].SourceId, "")
	checkCall(t, err)
	folder, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "案例", Kind: "folder"}, false, nil)
	checkCall(t, err)
	issued, err := s.work.IssueAgentToken(t.Context(), &space.IssueAgentTokenRequest{SpaceId: s.space, FolderId: folder, Label: "案例入口", Scopes: []string{"case:create"}})
	checkCall(t, err)
	req := &pb.WriteCaseRequest{SpaceId: s.space, FolderId: folder, System: "support", CaseId: "case-4", EventId: "start", Action: "create"}
	payload := &wiki.WriteCaseRequest{SpaceId: s.space, FolderId: folder, System: req.System, CaseId: req.CaseId, EventId: req.EventId, Action: req.Action, Title: "COPY_607", Solution: "核实结果", Confirmed: true, Evidence: []string{child.ID + "@" + child.Cursor + "#p1"}}
	agent, err := s.work.Authenticate(t.Context(), req.ProtoReflect(), "", "Bearer "+issued.Token)
	checkCall(t, err)
	written, err := s.work.WriteCase(agent, payload)
	checkCall(t, err)
	checkCall(t, checkDelivery(s.work, agent, req.ProtoReflect()))
	first, err := s.work.Read(ctx, s.space, written.Id, "")
	checkCall(t, err)
	relay := fixtureCopy(s, first, "RELAY_607")
	key := realtime.Key{Space: s.space, ID: relay.ID}
	admitted, err := s.Access(ctx, key, session)
	checkCall(t, err)
	update := document.New().Append("尚未保存的后续记录")
	checkCall(t, s.Commit(ctx, key, session, admitted, update))
	click := s.observed(relay.ID)
	status := &pb.DocumentStatusRequest{SpaceId: s.space, Id: relay.ID}
	peer := s.accountRequest(token, status)
	page := &pb.ListLibraryRequest{SpaceId: s.space}
	reading := s.accountRequest(token, page)
	visible := func(want bool) {
		t.Helper()
		current := s.accountRequest(token, page)
		list, err := s.work.ListLibrary(current, &wiki.ListLibraryRequest{SpaceId: s.space})
		checkCall(t, err)
		checkCall(t, checkDelivery(s.work, current, page.ProtoReflect()))
		found := map[string]bool{}
		for _, item := range list.Items {
			found[item.Id] = true
		}
		if found[relay.ID] != want || found[first.ID] != want || !found[folder] {
			t.Fatalf("unexpected library visibility: %v", found)
		}
	}
	visible(true)
	_, err = s.work.ListLibrary(reading, &wiki.ListLibraryRequest{SpaceId: s.space})
	checkCall(t, err)
	checkCall(t, checkDelivery(s.work, reading, page.ProtoReflect()))

	tree.denyAt.Store(1)
	if _, _, err = s.work.Sync(s.Context(), root.ID.String(), false); err == nil {
		t.Fatal("provider did not reject the branch")
	}
	visible(false)
	if checkDelivery(s.work, reading, page.ProtoReflect()) == nil || checkDelivery(s.work, peer, status.ProtoReflect()) == nil || checkDelivery(s.work, agent, req.ProtoReflect()) == nil {
		t.Fatal("a pending title, draft or event receipt escaped a permission hold")
	}
	if _, err = s.work.WriteCase(agent, payload); err == nil {
		t.Fatal("replayed a suspended case")
	}
	if _, err = s.Access(ctx, key, session); err == nil {
		t.Fatal("room still visible")
	}
	if _, err = s.Load(ctx, key); err == nil {
		t.Fatal("loaded a blocked replica")
	}
	if err = s.Commit(ctx, key, session, admitted, document.New().Append("后续修改")); err == nil {
		t.Fatal("old socket committed during access review")
	}
	if _, err = s.work.DocumentStatus(ctx, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: relay.ID}); err == nil {
		t.Fatal("exposed the blocked draft")
	}
	if _, err = s.work.SyncDocument(ctx, &wiki.SyncDocumentRequest{SpaceId: s.space, Id: relay.ID, Peer: &wiki.Collaborator{Client: "reader"}}); err == nil {
		t.Fatal("returned blocked history over the compatibility RPC")
	}
	if _, err = s.work.SaveCompleteDocument(ctx, click); err == nil {
		t.Fatal("saved through a suspended grant")
	}
	if _, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: first.ID, Title: "新标题"}, false, nil); err == nil {
		t.Fatal("changed a blocked title")
	}
	if _, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: folder}, true, nil); err == nil {
		t.Fatal("hidden children treated as an empty folder")
	}

	tree.denyAt.Store(0)
	s.pullCount(root, 0)
	visible(true)
	if _, err = s.Access(ctx, key, session); err != nil {
		t.Fatal(err)
	}
	now := s.observed(relay.ID)
	raw, err := s.Load(ctx, key)
	checkCall(t, err)
	replica := document.New()
	checkCall(t, replica.Apply(raw))
	if now.Sequence != click.Sequence || now.BaseVersion != click.BaseVersion || !replica.Matches(click.Snapshot) {
		t.Fatal("the hold changed the saved revision or the private draft")
	}
}

func TestLiveCompatibilitySyncHidesDeletedText(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	const removed = "RETIRED_TEXT_347"
	doc := document.New()
	initial := doc.Append(removed)
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: "当前检查点"}, false, initial)
	checkCall(t, err)
	offline := document.New()
	checkCall(t, offline.Apply(initial))
	offline.Append("断线期间输入的内容")
	req := &wiki.SyncDocumentRequest{SpaceId: s.space, Id: id, Mutation: "replace", Payload: doc.Replace("新的正文"), Peer: &wiki.Collaborator{Client: "compatibility"}}
	out, err := s.work.SyncDocument(ctx, req)
	checkCall(t, err)
	if len(out.Updates) != 1 || bytes.Contains(out.Updates[0], []byte(removed)) {
		t.Fatal("returned the original edit log instead of a current Yjs update")
	}
	fresh := document.New()
	checkCall(t, fresh.Apply(out.Updates[0]))
	got, err := fresh.Lines()
	checkCall(t, err)
	if len(got) != 1 || got[0].Text != "新的正文" || !fresh.Matches(doc.Snapshot()) {
		t.Fatal("checkpoint changed document identity or lost a deletion")
	}
	checkCall(t, offline.Apply(out.Updates[0]))
	merged, err := offline.Lines()
	checkCall(t, err)
	seen := map[string]bool{}
	for _, line := range merged {
		seen[line.Text] = true
	}
	if len(merged) != 2 || !seen["断线期间输入的内容"] || !seen["新的正文"] {
		t.Fatal("checkpoint erased offline edits or resurrected a deleted paragraph")
	}
	req.After = out.Cursor
	replay, err := s.work.SyncDocument(ctx, req)
	checkCall(t, err)
	if replay.Cursor != out.Cursor || len(replay.Updates) != 0 {
		t.Fatal("an acknowledged replay redelivered content")
	}
}
