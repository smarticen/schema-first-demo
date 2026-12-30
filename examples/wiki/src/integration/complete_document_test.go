package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	khttp "github.com/go-kratos/kratos/v3/transport/http"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	space "example.com/wiki/internal/biz/contracts/space"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

func TestDraftCannotEnterRawDownloadOrSearch(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "计划", Kind: "doc"}, false, document.New().Append(""))
	checkCall(t, err)
	input := &wiki.SyncDocumentRequest{SpaceId: s.space, Id: id, Mutation: "draft", Payload: document.New().Append("DRAFT_NOTE_ONLY"), Peer: &wiki.Collaborator{Client: "writer"}}
	_, err = s.work.SyncDocument(ctx, input)
	checkCall(t, err)
	seen := s.observed(id)
	if seen.BaseVersion != "" {
		t.Fatal("draft became an original")
	}
	file := &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: id}
	if _, err = s.work.GetRawFile(ctx, file); err == nil {
		t.Fatal("draft downloadable")
	}
	if h := s.query(&retrieve.SearchKnowledgeRequest{Query: "DRAFT_NOTE_ONLY"}); len(h.RawHits) != 0 || len(h.WikiHits) != 0 {
		t.Fatal("draft indexed", h)
	}
	if _, err = s.work.SaveCompleteDocument(t.Context(), seen); err == nil {
		t.Fatal("missing grant accepted")
	}
	_, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: id, Title: "新标题"}, false, nil)
	checkCall(t, err)
	if _, err = s.work.SaveCompleteDocument(ctx, seen); err == nil {
		t.Fatal("stale title accepted")
	}
	if _, err = s.work.Read(ctx, s.space, id, ""); err == nil {
		t.Fatal("rename froze another writer's draft")
	}
	version := s.complete(id)
	original, err := s.work.GetRawFile(ctx, file)
	checkCall(t, err)
	if original.Version != version || original.Title != "新标题" {
		t.Fatal(original)
	}
	input.Mutation, input.Payload = "more", document.New().Append("EXTRA_NOTE_ONLY")
	_, err = s.work.SyncDocument(ctx, input)
	checkCall(t, err)
	current, err := s.work.GetRawFile(ctx, file)
	checkCall(t, err)
	if current.Sha256 != original.Sha256 || current.Version != version {
		t.Fatal("new draft leaked to file", current)
	}
	raw, err := s.work.ReadRawSource(ctx, &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: id})
	checkCall(t, err)
	if strings.Contains(raw.Content, "EXTRA_NOTE_ONLY") || !strings.Contains(raw.Content, "DRAFT_NOTE_ONLY") {
		t.Fatal(raw.Content)
	}
}

func TestCompleteConcurrentWriters(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "轮班", Kind: "doc"}, false, document.New().Append("零点交接"))
	checkCall(t, err)
	edit := func(key string) error {
		_, err := s.work.ApplyChanges(ctx, biz.Mutation{Space: s.space, ID: id, Peer: biz.Presence{Client: "editor"}, Key: key, Payload: document.New().Append(key)})
		return err
	}
	checkCall(t, edit("已核对"))
	click := s.observed(id)
	start := make(chan struct{})
	done := make(chan error, 1)
	go func() { <-start; done <- edit("正在输入半句话") }()
	close(start)
	saved, saveErr := s.work.SaveCompleteDocument(ctx, click)
	checkCall(t, <-done)
	original, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if strings.Contains(original.Content, "正在输入半句话") {
		t.Fatal("included an unseen edit")
	}
	if saveErr == nil {
		if saved.Version != original.Cursor || !strings.Contains(original.Content, "已核对") {
			t.Fatal("incomplete save")
		}
	} else if !kerrors.IsConflict(saveErr) || original.Cursor != click.BaseVersion {
		t.Fatal("expected a save conflict preserving the previous revision", saveErr)
	}
	status, err := s.work.DocumentStatus(ctx, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(t, err)
	if !status.Dirty || status.Sequence <= click.Sequence {
		t.Fatal("lost a concurrent edit")
	}
	s.complete(id)
}

func TestCompleteFailedWritePreservesDraftAndPreviousVersion(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "巡检", Kind: "doc"}, false, document.New().Append("晚班"))
	checkCall(t, err)
	checkCall(t, s.exec(ctx, "CREATE TRIGGER simulated_write_failure BEFORE INSERT ON source_versions WHEN new.content LIKE '%SAVE_FAIL%' BEGIN SELECT RAISE(ABORT,'simulated failure'); END;"))
	_, err = s.work.ApplyChanges(ctx, biz.Mutation{Space: s.space, ID: id, Key: "edit", Peer: biz.Presence{Client: "editor"}, Payload: document.New().Append("SAVE_FAIL")})
	checkCall(t, err)
	click := s.observed(id)
	if _, err = s.work.SaveCompleteDocument(ctx, click); err == nil {
		t.Fatal("injected failure did not abort save")
	}
	old, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if old.Content != "晚班" || old.Cursor != click.BaseVersion {
		t.Fatal("source cursor advanced before successful commit")
	}
	status, err := s.work.DocumentStatus(ctx, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(t, err)
	if !status.Dirty || status.Sequence != click.Sequence || status.Version != click.BaseVersion {
		t.Fatal("draft not recoverable")
	}
}

type caseWriter struct {
	liveTest
	folder, token string
}

func (l liveTest) writer() caseWriter {
	l.Helper()
	folder, err := l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{Title: "值班案例", Kind: "folder"}, false, nil)
	checkCall(l.T, err)
	issued, err := l.work.IssueAgentToken(l.ctx, &space.IssueAgentTokenRequest{Label: "值班", SpaceId: l.space, FolderId: folder, Scopes: []string{"case:create", "case:update", "case:append"}})
	checkCall(l.T, err)
	return caseWriter{l, folder, issued.Token}
}

func (w caseWriter) submit(req *pb.WriteCaseRequest) (*pb.WriteCaseResponse, error) {
	header := http.Header{"Authorization": {"Bearer " + w.token}}
	return w.client.WriteCase(w.ctx, req, khttp.Header(&header))
}

func (w caseWriter) request(id string, sources ...string) *pb.WriteCaseRequest {
	return &pb.WriteCaseRequest{FolderId: w.folder, SpaceId: w.space, System: "ops", CaseId: id, EventId: "create", Action: "create", Title: id, Solution: "排查水位", Evidence: sources, Confirmed: true}
}

func TestCaseLineageAndTombstone(t *testing.T) {
	l, _, owner, _ := newLiveTest(t)
	writer := l.writer()
	submit, request := writer.submit, writer.request
	read := func(id string) biz.Snapshot {
		s, err := l.work.Read(l.ctx, l.space, id, "")
		checkCall(t, err)
		return s
	}
	ref := l.id + "@" + read(l.id).Cursor + "#p1"
	if _, err := submit(request("非法锚点", ref+"23")); err == nil {
		t.Fatal("unavailable anchor accepted")
	}
	firstReq := request("first", ref)
	a, err := submit(firstReq)
	checkCall(t, err)
	firstReq.Action, firstReq.EventId, firstReq.BaseVersion, firstReq.Evidence = "append", "update", a.Version, []string{"外部观察记录"}
	a, err = submit(firstReq)
	checkCall(t, err)
	verify := func() {
		content := read(a.Id)
		var refs []string
		checkCall(t, json.Unmarshal([]byte(content.Attributes["@upstream"]), &refs))
		if content.Attributes["@case"] != "true" || len(refs) != 1 || refs[0] != ref {
			t.Fatal("lost an upstream observation", content.Attributes)
		}
	}
	verify()
	secondReq := request("second", a.Id+"@"+a.Version+"#p1")
	b, err := submit(secondReq)
	checkCall(t, err)
	firstReq.Action, firstReq.EventId, firstReq.BaseVersion, firstReq.Evidence = "update", "cycle", a.Version, []string{b.Id + "@" + b.Version + "#p1"}
	if _, err = submit(firstReq); err == nil {
		t.Fatal("cycle admitted")
	}
	_, err = l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{ID: b.Id}, true, nil)
	checkCall(t, err)
	replay, err := submit(secondReq)
	checkCall(t, err)
	if !replay.Replayed || replay.Id != b.Id || replay.Version != b.Version {
		t.Fatal("old receipt was not available", replay)
	}
	secondReq.EventId = "recreate"
	if _, err = submit(secondReq); err == nil {
		t.Fatal("deleted case recreated")
	}
	if _, err = l.work.Read(l.ctx, l.space, b.Id, ""); err == nil {
		t.Fatal("replay restored content")
	}
	l.id = a.Id
	_, err = l.work.ApplyChanges(l.ctx, biz.Mutation{Space: l.space, ID: l.id, Key: "human", Peer: biz.Presence{Client: "editor"}, Payload: document.New().Append("负责人更正")})
	checkCall(t, err)
	_, err = l.complete(owner, l.persisted(owner))
	checkCall(t, err)
	verify()
}

func TestDraftWhitespaceAndRoleRecheck(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	r := document.New()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "存量材料", Kind: "doc"}, false, r.Append("意见"))
	checkCall(t, err)
	req := &wiki.SyncDocumentRequest{SpaceId: s.space, Id: id, Mutation: "indent", Payload: r.Replace("意见  "), Peer: &wiki.Collaborator{Client: "writer"}}
	_, err = s.work.SyncDocument(ctx, req)
	checkCall(t, err)
	s.complete(id)
	current, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if current.Content != "意见  " {
		t.Fatalf("lost trailing whitespace %q", current.Content)
	}
	click := s.observed(id)
	_, err = s.db.ExecContext(ctx, "UPDATE members SET role='viewer' WHERE space_id=? AND email=?", s.space, biz.User(ctx).Email)
	checkCall(t, err)
	if _, err = s.work.SaveCompleteDocument(ctx, click); err == nil {
		t.Fatal("demoted editor committed a revision")
	}
	req.Mutation, req.Payload = "stale", r.Append("已失权")
	if _, err = s.work.SyncDocument(ctx, req); err == nil {
		t.Fatal("demoted editor wrote through SyncDocument")
	}
	rename := &wiki.SaveLibraryItemRequest{SpaceId: s.space, Item: &wiki.LibraryItem{Id: id, Title: "已失权"}}
	if _, err = s.work.SaveLibraryItem(ctx, rename); err == nil {
		t.Fatal("demoted editor changed metadata")
	}
	status, err := s.work.DocumentStatus(ctx, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(t, err)
	if status.Sequence != click.Sequence || status.Title != click.Title || status.Dirty {
		t.Fatal("rejected write changed the draft")
	}
}

func TestCaseCopiesFollowEveryOriginal(t *testing.T) {
	l, store, owner, _ := newLiveTest(t)
	w := l.writer()
	seen := l.persisted(owner)
	a := l.id + "@" + seen.Version + "#p1"
	id, err := l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{Title: "水位", Kind: "doc"}, false, document.New().Append("原始读数"))
	checkCall(t, err)
	l.id = id
	b := id + "@" + l.persisted(owner).Version + "#p1"
	first, err := w.submit(w.request("first", a, b))
	checkCall(t, err)
	secondReq := w.request("second", first.Id+"@"+first.Version+"#p1")
	second, err := w.submit(secondReq)
	checkCall(t, err)
	_, err = l.work.ApplyChanges(l.ctx, biz.Mutation{Space: l.space, ID: id, Key: "corrected", Peer: biz.Presence{Client: "editor"}, Payload: document.New().Append("重新标定")})
	checkCall(t, err)
	file := func(c *pb.WriteCaseResponse) error {
		_, err := l.work.GetRawFile(l.ctx, &retrieve.GetRawFileRequest{SpaceId: l.space, FileId: c.Id, Version: c.Version})
		return err
	}
	checkCall(t, file(first))
	checkCall(t, file(second))
	rawCopies := func() int {
		var count int
		checkCall(t, store.db.QueryRowContext(l.ctx, `SELECT count(DISTINCT subject) FROM search_chunks
			WHERE space_id=? AND channel='raw' AND subject IN (?,?)`, l.space, first.Id, second.Id).Scan(&count))
		return count
	}
	if rawCopies() != 2 {
		t.Fatal("unsaved edits removed live observations")
	}
	_, err = l.complete(owner, l.persisted(owner))
	checkCall(t, err)
	var changed int
	checkCall(t, store.db.QueryRowContext(l.ctx, `SELECT count(*) FROM page_changes
		WHERE space_id=? AND run_id=? AND operation='retract'`, l.space, "withdraw/"+id).Scan(&changed))
	if changed != 0 || rawCopies() != 0 {
		t.Fatal("a withdrawn unpublished copy must leave the raw index without mutating unrelated pages")
	}
	if file(first) == nil || file(second) == nil {
		t.Fatal("an outdated joint observation was delivered through a copy")
	}
	replay, err := w.submit(secondReq)
	checkCall(t, err)
	if !replay.Replayed || file(second) == nil {
		t.Fatal("replaying the receipt restored the outdated copy")
	}
	if _, err = w.submit(w.request("new", a, b)); err == nil {
		t.Fatal("new copy cited an outdated observation")
	}
}

func TestDirectoryRenameKeepsConcurrentBodyAndRejectsStaleMetadata(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	body := document.New()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: "记录", Kind: "doc"}, false, body.Append("旧原件"))
	checkCall(t, err)
	read := func() *wiki.LibraryItem {
		t.Helper()
		rows, err := s.work.ListLibrary(ctx, &wiki.ListLibraryRequest{SpaceId: s.space})
		checkCall(t, err)
		for _, item := range rows.Items {
			if item.Id == id && item.Etag != "" {
				return item
			}
		}
		t.Fatal("missing directory validator")
		return nil
	}
	rename := func(item *wiki.LibraryItem, remove bool) error {
		_, err := s.work.SaveLibraryItem(ctx, &wiki.SaveLibraryItemRequest{SpaceId: s.space, Item: item, Remove: remove})
		return err
	}
	first, stale := read(), read()
	_, err = s.work.SyncDocument(ctx, &wiki.SyncDocumentRequest{SpaceId: s.space, Id: id, Mutation: "parallel", Payload: body.Replace("未保存的协作正文"), Peer: &wiki.Collaborator{Client: "writer"}})
	checkCall(t, err)
	if read().Etag != first.Etag {
		t.Fatal("typing invalidated an unrelated title edit")
	}
	first.Title = "现场记录"
	checkCall(t, rename(first, false))
	for _, remove := range []bool{false, true} {
		stale.Title = "迟到的修改"
		if err := rename(stale, remove); !kerrors.IsConflict(err) || kerrors.Reason(err) != "LIBRARY_CHANGED" {
			t.Fatalf("stale operation remove=%t: %v", remove, err)
		}
	}
	if got := read(); got.Title != first.Title || got.Etag == first.Etag {
		t.Fatal("a stale metadata write replaced the title")
	}
	before, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if before.Content != "旧原件" {
		t.Fatal("directory operation published a draft")
	}
	s.complete(id)
	after, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if after.Content != "未保存的协作正文" {
		t.Fatal("collaborative body was lost")
	}
}
