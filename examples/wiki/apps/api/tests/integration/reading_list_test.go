package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/domain"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (l liveTest) insertReadingPage(f *fixture, space, title string) string {
	l.Helper()
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := f.db.ExecContext(l.ctx, "INSERT INTO wiki_pages(id,space_id,page_key,title,created_at,updated_at) VALUES(?,?,?,?,?,?)",
		id, space, "reading/"+id, title, now, now)
	checkCall(l.T, err)
	return id
}

func TestReadingListLifecycle(t *testing.T) {
	l, f, owner, editor := newLiveTest(t)
	ctx, c := l.ctx, l.client
	page := l.insertReadingPage(f, l.space, "初版")
	created, err := c.CreateReadingList(ctx, &pb.CreateReadingListRequest{SpaceId: l.space, Title: "  周末  ", FirstPageId: page}, memberSession(owner))
	checkCall(t, err)
	if created.Title != "周末" || created.Version != 1 || len(created.Pages) != 1 || created.Pages[0].PageId != page || created.Pages[0].PageKey != "reading/"+page || created.Pages[0].Read {
		t.Fatalf("created %v", created)
	}
	key := &pb.GetReadingListRequest{SpaceId: l.space, Id: created.Id}
	_, err = c.CreateReadingList(ctx, &pb.CreateReadingListRequest{SpaceId: l.space, Title: "周末"}, memberSession(owner))
	expectStatus(t, err, 409)
	next, err := c.CreateReadingList(ctx, &pb.CreateReadingListRequest{SpaceId: l.space, Title: "随笔"}, memberSession(owner))
	checkCall(t, err)
	batch, err := c.ListReadingLists(ctx, &pb.ListReadingListsRequest{SpaceId: l.space, PageSize: 1}, memberSession(owner))
	checkCall(t, err)
	if len(batch.ReadingLists) != 1 || batch.ReadingLists[0].Id != next.Id || batch.NextPageToken == "" {
		t.Fatalf("first page %v", batch)
	}
	last, err := c.ListReadingLists(ctx, &pb.ListReadingListsRequest{SpaceId: l.space, PageSize: 1, PageToken: batch.NextPageToken}, memberSession(owner))
	checkCall(t, err)
	if len(last.ReadingLists) != 1 || last.ReadingLists[0].Id != created.Id || len(last.ReadingLists[0].Pages) > 0 || last.NextPageToken != "" {
		t.Fatalf("second page %v", last)
	}
	_, err = c.ListReadingLists(ctx, &pb.ListReadingListsRequest{SpaceId: l.space, PageToken: "bad"}, memberSession(owner))
	expectStatus(t, err, 400)
	rename := &pb.UpdateReadingListRequest{SpaceId: l.space, Id: created.Id, Title: "随笔", Version: 1}
	_, err = c.UpdateReadingList(ctx, rename, memberSession(owner))
	expectStatus(t, err, 409)
	rename.Title = "周末精读"
	list, err := c.UpdateReadingList(ctx, rename, memberSession(owner))
	checkCall(t, err)
	if list.Title != rename.Title || list.Version != 2 || len(list.Pages) != 1 {
		t.Fatal(list)
	}
	_, err = c.UpdateReadingList(ctx, rename, memberSession(owner))
	expectStatus(t, err, 409)
	_, err = c.DeleteReadingList(ctx, &pb.DeleteReadingListRequest{SpaceId: l.space, Id: list.Id, Version: 1}, memberSession(owner))
	expectStatus(t, err, 409)
	change := func(action pb.ReadingListPageAction) {
		t.Helper()
		list, err = c.ChangeReadingListPage(ctx, &pb.ChangeReadingListPageRequest{SpaceId: l.space, Id: list.Id, PageId: page, Action: action, Version: list.Version}, memberSession(owner))
		checkCall(t, err)
	}
	change(pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_READ)
	change(pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_ADD)
	if list.Version != 3 || len(list.Pages) != 1 || !list.Pages[0].Read {
		t.Fatal(list)
	}
	change(pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_UNREAD)
	if list.Pages[0].Read {
		t.Fatal(list)
	}
	change(pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_REMOVE)
	if len(list.Pages) != 0 {
		t.Fatal(list)
	}
	change(pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_ADD)

	// Read the same row through Connect and gRPC, including account isolation.
	connectClient := connect.NewClient[pb.GetReadingListRequest, pb.ReadingList](http.DefaultClient, l.url+"/rpc"+pb.WikiService_GetReadingList_FullMethodName)
	req := connect.NewRequest(key)
	req.Header().Set("Cookie", "wiki_session="+owner)
	reply, err := connectClient.CallUnary(ctx, req)
	checkCall(t, err)
	if reply.Msg.Version != list.Version || len(reply.Msg.Pages) != 1 {
		t.Fatal(reply.Msg)
	}
	grpcClient := l.grpcWiki()
	forReader := metadata.AppendToOutgoingContext(ctx, "cookie", "wiki_session="+owner)
	got, err := grpcClient.GetReadingList(forReader, key)
	checkCall(t, err)
	if got.Title != list.Title || len(got.Pages) != 1 {
		t.Fatal(got)
	}
	_, err = grpcClient.GetReadingList(metadata.AppendToOutgoingContext(ctx, "cookie", "wiki_session="+editor), key)
	if status.Code(err) != codes.NotFound {
		t.Fatalf("wrong reader: %v", err)
	}
	_, err = grpcClient.CreateReadingList(forReader, &pb.CreateReadingListRequest{SpaceId: l.space, Title: "  "})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("gRPC validation: %v", err)
	}

	_, err = c.DeleteReadingList(ctx, &pb.DeleteReadingListRequest{SpaceId: l.space, Id: list.Id, Version: list.Version}, memberSession(owner))
	checkCall(t, err)
	_, err = c.GetReadingList(ctx, key, memberSession(owner))
	expectStatus(t, err, 404)
	var n int
	checkCall(t, f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM reading_list_pages WHERE list_id=?", list.Id).Scan(&n))
	if n != 0 {
		t.Fatal("deleted list left page references")
	}
}

func TestReadingListTransaction(t *testing.T) {
	l, f, owner, editor := newLiveTest(t)
	ctx, c := l.ctx, l.client
	var otherSpace string
	checkCall(t, f.db.QueryRowContext(ctx, "SELECT space_id FROM members WHERE email='b@example.org' AND role='owner' LIMIT 1").Scan(&otherSpace))
	otherPage := l.insertReadingPage(f, otherSpace, "其他空间")
	page := l.insertReadingPage(f, l.space, "共享页面")
	create := &pb.CreateReadingListRequest{SpaceId: l.space, Title: "私有清单", FirstPageId: otherPage}
	_, err := c.CreateReadingList(ctx, create, memberSession(owner))
	expectStatus(t, err, 404)
	// The initial list insert must roll back together with the rejected page.
	create.FirstPageId = page
	created, err := c.CreateReadingList(ctx, create, memberSession(owner))
	checkCall(t, err)
	key := &pb.GetReadingListRequest{SpaceId: l.space, Id: created.Id}
	_, err = c.ChangeReadingListPage(ctx, &pb.ChangeReadingListPageRequest{
		SpaceId: l.space, Id: created.Id, Version: 1, PageId: otherPage, Action: pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_ADD,
	}, memberSession(owner))
	expectStatus(t, err, 404)
	loaded, err := c.GetReadingList(ctx, key, memberSession(owner))
	checkCall(t, err)
	if loaded.Version != 1 || len(loaded.Pages) != 1 || loaded.Pages[0].Title != "共享页面" {
		t.Fatalf("partial write %v", loaded)
	}

	admin := biz.WithUser(ctx, biz.Account{Email: "a@example.org"})
	member := biz.Member{Email: "b@example.org", Role: "viewer"}
	checkCall(t, l.work.Manage(admin, l.space, "role", member))
	empty, err := c.ListReadingLists(ctx, &pb.ListReadingListsRequest{SpaceId: l.space}, memberSession(editor))
	checkCall(t, err)
	if len(empty.ReadingLists) != 0 {
		t.Fatal("another member's lists appeared")
	}
	personal, err := c.CreateReadingList(ctx, create, memberSession(editor))
	checkCall(t, err)
	if personal.Id == created.Id {
		t.Fatal("members shared a reading list")
	}
	_, err = c.GetReadingList(ctx, key, memberSession(editor))
	expectStatus(t, err, 404)
	_, err = c.UpdateReadingList(ctx, &pb.UpdateReadingListRequest{SpaceId: l.space, Id: created.Id, Version: 1, Title: "不可修改"}, memberSession(editor))
	expectStatus(t, err, 404)
	_, err = c.DeleteReadingList(ctx, &pb.DeleteReadingListRequest{SpaceId: l.space, Id: created.Id, Version: 1}, memberSession(editor))
	expectStatus(t, err, 404)
	_, err = c.GetReadingList(ctx, &pb.GetReadingListRequest{SpaceId: otherSpace, Id: personal.Id}, memberSession(editor))
	expectStatus(t, err, 404)
	_, err = c.GetReadingList(ctx, key)
	expectStatus(t, err, 401)
	_, err = c.CreateReadingList(ctx, &pb.CreateReadingListRequest{SpaceId: l.space, Title: "   "}, memberSession(owner))
	expectStatus(t, err, 400)

	// Reads use live directory visibility and never a stored snapshot of the title.
	_, err = f.db.ExecContext(ctx, "UPDATE wiki_pages SET title='现标题' WHERE id=?", page)
	checkCall(t, err)
	loaded, err = c.GetReadingList(ctx, key, memberSession(owner))
	checkCall(t, err)
	if loaded.Pages[0].Title != "现标题" {
		t.Fatal(loaded)
	}
	_, err = f.db.ExecContext(ctx, "UPDATE wiki_pages SET archived=1 WHERE id=?", page)
	checkCall(t, err)
	loaded, err = c.GetReadingList(ctx, key, memberSession(owner))
	checkCall(t, err)
	if len(loaded.Pages) != 0 {
		t.Fatalf("archived page disclosed %v", loaded)
	}
	checkCall(t, l.work.Manage(admin, l.space, "remove", member))
	_, err = c.GetReadingList(ctx, &pb.GetReadingListRequest{SpaceId: l.space, Id: personal.Id}, memberSession(editor))
	expectStatus(t, err, 403)
	var n int
	checkCall(t, f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM reading_lists WHERE id=?", personal.Id).Scan(&n))
	if n != 0 {
		t.Fatal("revoked membership retained personal lists")
	}
	if _, err = l.work.GetReadingList(biz.WithUser(ctx, biz.Account{Email: "b@example.org"}), l.space, personal.Id); err == nil {
		t.Fatal("revoked in-process actor")
	}
	if _, err = l.work.GetReadingList(ctx, l.space, created.Id); err == nil {
		t.Fatal("missing identity")
	}
	if _, err = l.work.UpdateReadingList(biz.WithUser(ctx, biz.Account{Email: "a@example.org"}), l.space, created.Id, 0, "test"); err != domain.ErrReadingListInvalidArgument {
		t.Fatal(err)
	}
}

func TestReadingListProgress(t *testing.T) {
	l, f, _, _ := newLiveTest(t)
	ctx := biz.WithUser(l.ctx, biz.Account{Email: "a@example.org"})
	moon := l.insertReadingPage(f, l.space, "月相")
	cloud := l.insertReadingPage(f, l.space, "云")
	list, err := l.work.CreateReadingList(ctx, l.space, "天空", moon)
	checkCall(t, err)
	id := list.ID.String()
	change := func(page string, action domain.ReadingPageAction, version int64) {
		t.Helper()
		list, err = l.work.ChangeReadingListPage(ctx, l.space, id, list.Version, page, action)
		checkCall(t, err)
		if list.Version != version {
			t.Fatalf("action %d: got version %d, want %d", action, list.Version, version)
		}
	}
	change(moon, domain.MarkReadingPageRead, 2)
	change(cloud, domain.AddReadingPage, 3)
	change(moon, domain.AddReadingPage, 3)
	change(moon, domain.MarkReadingPageRead, 3)
	if len(list.Pages) != 2 || list.Pages[0].PageID != moon || !list.Pages[0].Read || list.Pages[1].Read {
		t.Fatalf("duplicate save changed order or progress: %+v", list.Pages)
	}
	change(moon, domain.MarkReadingPageUnread, 4)
	change(moon, domain.MarkReadingPageUnread, 4)
	change(moon, domain.RemoveReadingPage, 5)
	change(moon, domain.AddReadingPage, 6)
	for _, tc := range []struct {
		version int64
		page    string
		action  domain.ReadingPageAction
		want    error
	}{
		{5, moon, domain.AddReadingPage, domain.ErrReadingListConflict},
		{6, "absent", domain.MarkReadingPageRead, domain.ErrReadingListPageUnavailable},
		{6, moon, 0, domain.ErrReadingListInvalidArgument},
	} {
		got, err := l.work.ChangeReadingListPage(ctx, l.space, id, tc.version, tc.page, tc.action)
		if got != nil || err != tc.want {
			t.Fatalf("action %d: got %v, %v, want %v", tc.action, got, err, tc.want)
		}
	}
	got, err := l.work.GetReadingList(ctx, l.space, id)
	checkCall(t, err)
	if got.Version != 6 || len(got.Pages) != 2 || got.Pages[0].PageID != cloud || got.Pages[1].PageID != moon || got.Pages[1].Read {
		t.Fatalf("unexpected state after re-adding page: %+v", got)
	}
}

func TestReadingListConcurrentChanges(t *testing.T) {
	l, f, owner, _ := newLiveTest(t)
	pages := []string{l.insertReadingPage(f, l.space, "甲"), l.insertReadingPage(f, l.space, "乙")}
	list, err := l.client.CreateReadingList(l.ctx, &pb.CreateReadingListRequest{
		SpaceId: l.space, Title: strings.Repeat("夜", 80),
	}, memberSession(owner))
	checkCall(t, err)
	_, err = l.client.CreateReadingList(l.ctx, &pb.CreateReadingListRequest{
		SpaceId: l.space, Title: strings.Repeat("夜", 81),
	}, memberSession(owner))
	expectStatus(t, err, 400)
	// Competing tabs must see one success and one version conflict. Reload
	// through the service to verify the committed state matches the winner.
	compete := func(first, second *pb.ChangeReadingListPageRequest) *pb.ReadingList {
		t.Helper()
		type result struct {
			request *pb.ChangeReadingListPageRequest
			list    *pb.ReadingList
			err     error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		for _, req := range []*pb.ChangeReadingListPageRequest{first, second} {
			go func() {
				<-start
				updated, err := l.client.ChangeReadingListPage(l.ctx, req, memberSession(owner))
				results <- result{req, updated, err}
			}()
		}
		close(start)
		winner, loser := <-results, <-results
		if winner.err != nil {
			winner, loser = loser, winner
		}
		checkCall(t, winner.err)
		if kerrors.Code(loser.err) != 409 || kerrors.Reason(loser.err) != "READING_LIST_VERSION_CONFLICT" {
			t.Fatalf("expected a version conflict, got %v", loser.err)
		}
		got, err := l.client.GetReadingList(l.ctx, &pb.GetReadingListRequest{SpaceId: l.space, Id: list.Id}, memberSession(owner))
		checkCall(t, err)
		if got.Version != first.Version+1 || !proto.Equal(got, winner.list) {
			t.Fatalf("stored %v, successful response %v", got, winner.list)
		}
		if winner.request.Action == pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_REMOVE {
			if len(got.Pages) != 0 {
				t.Fatalf("winning removal did not remove page: %v", got)
			}
		} else {
			wantRead := winner.request.Action == pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_READ
			if len(got.Pages) != 1 || got.Pages[0].PageId != winner.request.PageId || got.Pages[0].Read != wantRead {
				t.Fatalf("winning request %v, stored %v", winner.request, got)
			}
		}
		return got
	}
	request := func(page string, version int64, action pb.ReadingListPageAction) *pb.ChangeReadingListPageRequest {
		return &pb.ChangeReadingListPageRequest{SpaceId: l.space, Id: list.Id, PageId: page, Version: version, Action: action}
	}
	add := pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_ADD
	got := compete(request(pages[0], list.Version, add), request(pages[1], list.Version, add))
	page := got.Pages[0].PageId
	compete(request(page, got.Version, pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_MARK_READ),
		request(page, got.Version, pb.ReadingListPageAction_READING_LIST_PAGE_ACTION_REMOVE))
}

func TestReadingListDelivery(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	src := s.source("观测记录", "原始观测数据", nil, nil)
	s.refresh("succeeded")
	pages := s.pages()
	if len(pages) != 1 {
		t.Fatalf("expected a published page, got %d", len(pages))
	}
	const email = "reader@example.org"
	_, token, err := s.work.Signup(ctx, email, "Reader", "temporary test passphrase")
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,?,'viewer')", s.space, email)
	checkCall(t, err)
	actor := biz.WithUser(ctx, biz.Account{Email: email})
	page := pages[0].ID.String()
	list, err := s.work.CreateReadingList(actor, s.space, "观测", page)
	checkCall(t, err)
	key := &pb.GetReadingListRequest{SpaceId: s.space, Id: list.ID.String()}
	_, agent, err := s.work.Issue(ctx, s.space, "只读", []string{"wiki:read"})
	checkCall(t, err)
	for _, request := range []proto.Message{
		key, &pb.ListReadingListsRequest{SpaceId: s.space}, &pb.CreateReadingListRequest{SpaceId: s.space},
		&pb.UpdateReadingListRequest{SpaceId: s.space}, &pb.DeleteReadingListRequest{SpaceId: s.space},
		&pb.ChangeReadingListPageRequest{SpaceId: s.space},
	} {
		_, err = s.work.Authenticate(ctx, request.ProtoReflect(), "", "Bearer "+agent)
		expectStatus(t, err, 403)
	}
	// A response already assembled before the source was withdrawn must not
	// be delivered, even if the reader still belongs to the same space.
	grant, err := s.work.Authenticate(ctx, key.ProtoReflect(), token, "")
	checkCall(t, err)
	got, err := s.work.GetReadingList(grant, s.space, key.Id)
	checkCall(t, err)
	if len(got.Pages) != 1 {
		t.Fatal(got)
	}
	checkCall(t, checkDelivery(s.work, grant, key.ProtoReflect()))
	checkCall(t, s.deleteSource(ctx, src.ID))
	if err = checkDelivery(s.work, grant, key.ProtoReflect()); kerrors.Reason(err) != "WORKSPACE_SNAPSHOT_CHANGED" {
		t.Fatalf("delivered withdrawn content: %v", err)
	}
	got, err = s.work.GetReadingList(actor, s.space, key.Id)
	checkCall(t, err)
	if len(got.Pages) != 0 {
		t.Fatalf("withdrawn page still visible: %v", got)
	}
	_, err = s.work.ChangeReadingListPage(actor, s.space, key.Id, got.Version, page, domain.AddReadingPage)
	expectStatus(t, err, 404)
}
