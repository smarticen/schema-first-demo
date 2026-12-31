package integration

import (
	"context"
	"reflect"
	"testing"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/biz"
	"example.com/wiki/internal/domain"
	space "example.com/wiki/internal/domain/contracts/space"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"
)

func TestOwnerGrantsAndReceipts(t *testing.T) {
	f := newTestData(t)
	work := f.work
	const alice, bob, carol = "alice@example.org", "bob@example.org", "carol@example.org"
	member := func(email string) context.Context { return biz.WithUser(t.Context(), biz.Account{Email: email}) }
	a, b, c := member(alice), member(bob), member(carol)
	team, err := f.createSpace(a, &domain.Space{Name: "团队空间", Slug: "team"})
	checkCall(t, err)
	id := team.ID.String()
	invite, token, err := work.Invite(a, id, bob, "owner")
	checkCall(t, err)
	req := &space.AcceptInvitationRequest{InvitationId: invite}
	for _, r := range []*space.AcceptInvitationRequest{req, req, {Token: token}} {
		reply, err := work.AcceptInvitation(b, r)
		checkCall(t, err)
		if reply.Role != "owner" || reply.SpaceId != id {
			t.Fatal(reply)
		}
	}
	who := func(ctx context.Context, email, role string) error {
		return work.Manage(ctx, id, "role", biz.Member{Email: email, Role: role})
	}
	_, old, err := work.Invite(b, id, carol, "admin")
	checkCall(t, err)
	checkCall(t, who(a, bob, "admin"))
	if _, _, err = work.Accept(c, old); err == nil {
		t.Fatal("an obsolete inviter grant was accepted")
	}
	for _, role := range []string{"editor", "admin", "owner"} {
		if _, _, err = work.Invite(b, id, carol, role); err == nil {
			t.Fatal("admin invited", role)
		}
	}
	_, old, err = work.Invite(b, id, carol, "viewer")
	checkCall(t, err)
	_, current, err := work.Invite(a, id, carol, "viewer")
	checkCall(t, err)
	if _, _, err = work.Accept(c, old); err == nil {
		t.Fatal("superseded invitation accepted")
	}
	_, _, err = work.Accept(c, current)
	checkCall(t, err)
	if who(b, carol, "editor") == nil || work.Manage(b, id, "remove", biz.Member{Email: carol}) == nil {
		t.Fatal("admin managed an existing member")
	}
	checkCall(t, work.Manage(a, id, "remove", biz.Member{Email: bob}))
	if _, err = work.AcceptInvitation(b, req); err == nil {
		t.Fatal("receipt outlived membership")
	}
	if _, _, err = work.Accept(b, token); err == nil {
		t.Fatal("token restored membership")
	}
	if _, err = f.db.ExecContext(a, `DELETE FROM members WHERE email=? AND space_id=?`, alice, id); err == nil {
		t.Fatal("last owner removed")
	}
}

func (s scenario) generation() int64 {
	s.Helper()
	var epoch int64
	checkCall(s.T, s.db.QueryRowContext(s.Context(), `SELECT generation FROM publication_fences WHERE space_id=?`, s.space).Scan(&epoch))
	return epoch
}

func TestDirectoryCannotCrossCuts(t *testing.T) {
	s := example(t)
	a := s.source("手册 A", "第一条", nil, nil)
	s.source("手册 B", "第二条", nil, nil)
	s.source("手册 C", "第三条", nil, nil)
	s.refresh("succeeded")
	ask := &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "*", Limit: 1}
	page, err := s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	if len(page.Items) != 1 || page.NextCursor == "" || page.NextCursor == page.Items[0].Id {
		t.Fatal("unbound cursor", page)
	}
	ask.Cursor = page.NextCursor
	rest, err := s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	if len(rest.Items) != 1 || rest.Items[0].Id == page.Items[0].Id || rest.NextCursor == "" {
		t.Fatal(rest)
	}
	ask.Cursor = rest.NextCursor
	last, err := s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	if last.Total != 3 || len(last.Items) != 1 || last.NextCursor != "" || last.Items[0].Id == page.Items[0].Id || last.Items[0].Id == rest.Items[0].Id {
		t.Fatal("missing or repeated final page", last)
	}
	ask.Cursor = page.NextCursor
	initial := s.generation()
	s.refresh("succeeded")
	if s.generation() != initial {
		t.Fatal("a clean refresh allocated a publication")
	}
	ask.Query = "手册"
	if _, err = s.work.BrowseDirectory(s.Context(), ask); err == nil {
		t.Fatal("cursor reused for a different query")
	}
	ask.Query = ""
	ctx := biz.WithUser(s.Context(), biz.Account{Email: "other@example.org"})
	if _, err = s.work.BrowseDirectory(ctx, ask); err == nil {
		t.Fatal("cursor reused for a different caller")
	}
	_, err = s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	a.Config["content"] = "新修订"
	s.saveAndSync(a)
	if _, err = s.work.BrowseDirectory(s.Context(), ask); err == nil {
		t.Fatal("cursor reused after synchronization")
	}
	if s.generation() != initial {
		t.Fatal("an observation advanced the publication counter")
	}
	ask.Cursor = ""
	before, err := s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	// A is pending and cannot supply a directory item. B and C must
	// still produce a real cursor which the new publication invalidates.
	if before.Total != 2 || len(before.Items) != 1 || before.NextCursor == "" || before.Items[0].Title == "手册 A" {
		t.Fatal("old A visible or missing B/C cursor", before)
	}
	ask.Cursor = before.NextCursor
	other, err := s.work.BrowseDirectory(s.Context(), ask)
	checkCall(t, err)
	if len(other.Items) != 1 || other.NextCursor != "" || other.Items[0].Id == before.Items[0].Id || other.Items[0].Title == "手册 A" {
		t.Fatal("bad page after synchronization", other)
	}
	s.refresh("succeeded")
	ask.Cursor = before.NextCursor
	if _, err = s.work.BrowseDirectory(s.Context(), ask); err == nil {
		t.Fatal("cursor reused after publication")
	}
	checkCall(t, s.deleteSource(s.Context(), a.ID))
	if s.generation() != initial+1 {
		t.Fatal("withdrawal counted as publication")
	}
}

func TestReadGrantCannotRevive(t *testing.T) {
	f := newTestData(t)
	ctx := t.Context()
	id, err := f.deps.Space.CreateSpace(ctx, &domain.Space{Name: "旧权限", Slug: "read-grant"})
	checkCall(t, err)
	key := id.ID.String()
	const email = "reader@example.org"
	_, token, err := f.work.Signup(ctx, email, "Reader", "temporary test passphrase")
	checkCall(t, err)
	if _, err = f.db.ExecContext(ctx, `INSERT INTO members VALUES(?,?,'viewer')`, key, email); err != nil {
		t.Fatal(err)
	}
	req := &pb.BrowseDirectoryRequest{SpaceId: key, NodeType: "*"}
	ticket := &wiki.BrowseDirectoryRequest{SpaceId: key, NodeType: "*"}
	grant, err := f.work.Authenticate(ctx, req.ProtoReflect(), token, "")
	checkCall(t, err)
	_, err = f.work.BrowseDirectory(grant, ticket)
	checkCall(t, err)
	_, err = f.db.ExecContext(ctx, `DELETE FROM members WHERE space_id=? AND email=?`, key, email)
	checkCall(t, err)
	if _, err = f.work.BrowseDirectory(grant, ticket); err == nil {
		t.Fatal("revoked in-flight grant delivered")
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO members VALUES(?,?,'viewer')`, key, email)
	checkCall(t, err)
	if _, err = f.work.BrowseDirectory(grant, ticket); err == nil {
		t.Fatal("rejoined membership revived an old request")
	}
	renewed, err := f.work.Authenticate(ctx, req.ProtoReflect(), token, "")
	checkCall(t, err)
	_, err = f.work.BrowseDirectory(renewed, ticket)
	checkCall(t, err)
	checkCall(t, f.work.Logout(ctx, token))
	if _, err = f.work.BrowseDirectory(renewed, ticket); err == nil {
		t.Fatal("logged-out session delivered")
	}
}

func TestDeliveryRechecksAuthorizationAndInputs(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	_, token, err := s.work.Issue(ctx, s.space, "只读", []string{"wiki:read"})
	checkCall(t, err)
	req := (&pb.BrowseDirectoryRequest{SpaceId: s.space}).ProtoReflect()
	open := func() context.Context {
		t.Helper()
		ticket, err := s.work.Authenticate(ctx, req, "", "Bearer "+token)
		checkCall(t, err)
		_, err = s.work.BrowseDirectory(ticket, &wiki.BrowseDirectoryRequest{SpaceId: s.space})
		checkCall(t, err)
		return ticket
	}
	first := open()
	checkCall(t, checkDelivery(s.work, first, req))
	s.source("新来源", "已知变更", nil, nil)
	if err := checkDelivery(s.work, first, req); kerrors.Code(err) != 400 || kerrors.Reason(err) != "WORKSPACE_SNAPSHOT_CHANGED" {
		t.Fatalf("expected stale input rejection, got %v", err)
	}
	second := open()
	checkCall(t, checkDelivery(s.work, second, req))
	s.refresh("succeeded")
	if err := checkDelivery(s.work, second, req); kerrors.Code(err) != 400 || kerrors.Reason(err) != "WORKSPACE_SNAPSHOT_CHANGED" {
		t.Fatalf("expected stale publication rejection, got %v", err)
	}
	third := open()
	_, err = s.db.ExecContext(ctx, "DELETE FROM agent_tokens WHERE space_id=?", s.space)
	checkCall(t, err)
	if err := checkDelivery(s.work, third, req); kerrors.Code(err) != 403 {
		t.Fatalf("expected revoked credential rejection, got %v", err)
	}
}

func TestDirectoryPaginationIgnoresVectorProgress(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "演示", SchemaKey: "demo"})
	for i, name := range []string{"指南甲", "指南乙", "指南丙", "指南丁", "指南戊"} {
		if i == 3 {
			kind = nil
		}
		s.source(name, "原文"+name, kind, nil)
	}
	s.refresh("succeeded")
	ctx := t.Context()
	// Force ties across both categories and at page boundaries.
	_, err := s.db.ExecContext(ctx, "UPDATE wiki_pages SET updated_at=? WHERE space_id=?", "2030-01-01T10:00:00Z", s.space)
	checkCall(t, err)
	for scope, total := range map[string]int{"*": 5, "demo": 3, "sources": 2, "no-such-type": 0} {
		s.checkDirectoryPagination(scope, total)
	}
}

func (s scenario) checkDirectoryPagination(scope string, total int) {
	s.Helper()
	ctx := s.Context()
	ask := &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: scope, Limit: 1}
	seen := 0
	var last string
	for {
		page, err := s.work.BrowseDirectory(ctx, ask)
		checkCall(s.T, err)
		if int(page.Total) != total || len(page.Items) > 1 || (total > 0 && len(page.Items) == 0) {
			s.Fatal(scope, page)
		}
		if total == 0 {
			break
		}
		first := page.Items[0]
		if (last != "" && first.Id >= last) || first.TopicId == "" {
			s.Fatal(scope, page)
		}
		exact, err := s.work.BrowseDirectory(ctx, &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: scope, Query: first.TopicId})
		checkCall(s.T, err)
		if exact.Total != 1 || len(exact.Items) != 1 || exact.Items[0].Id != first.Id {
			s.Fatal(scope, exact)
		}
		last = first.Id
		seen++
		if page.NextCursor == "" {
			break
		}
		ask.Cursor = page.NextCursor
		result, err := s.db.ExecContext(ctx, s.statement("UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE space_id=?", "UPDATE search_chunks SET index_stamp=gen_random_uuid()::text WHERE space_id=?"), s.space)
		checkCall(s.T, err)
		count, err := result.RowsAffected()
		checkCall(s.T, err)
		if count < 1 {
			s.Fatal("test requires a live projection")
		}
	}
	if seen != total {
		s.Fatalf("%s visited %d of %d", scope, seen, total)
	}
}

func TestSingleReadAndWholeInventoryAgree(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "方法", SchemaKey: "methods"})
	material := s.source("设置", "进入选项界面", kind, nil)
	s.source("说明", "别的普通原件", nil, nil)
	s.refresh("succeeded")
	ctx := t.Context()
	compare := func(stage string, count int) map[string]*domain.WikiPage {
		t.Helper()
		pages, err := s.listWikiPages(ctx, aipquery.ListScope("space_id", s.space))
		checkCall(t, err)
		if len(pages) != count {
			t.Fatalf("%s: got %d pages, want %d", stage, len(pages), count)
		}
		index := map[string]*domain.WikiPage{}
		for _, want := range pages {
			index[want.Title] = want
			got, err := s.getWikiPage(ctx, want.ID)
			checkCall(t, err)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: individual page diverged from full inventory: %v vs %v", stage, got, want)
			}
		}
		return index
	}
	first := compare("published", 2)
	old, other := first["设置"], first["说明"]
	if old == nil || other == nil {
		t.Fatal("missing original pages", first)
	}
	material.Config["content"] = "打开新版设置"
	s.saveAndSync(material)
	// Only the unrelated page still has current evidence. A direct
	// bookmark may report pending without exposing the superseded text.
	pending := compare("pending", 1)
	if pending["说明"] == nil || pending["说明"].ID != other.ID {
		t.Fatal("unaffected page missing during replacement", pending)
	}
	link, err := s.getWikiPage(ctx, old.ID)
	checkCall(t, err)
	if link.ID != old.ID || link.Quality != "pending" || link.Title == old.Title ||
		link.MarkdownBody != "" || link.Summary != "" || len(link.SourceRefs) != 0 ||
		string(link.Entries) != "[]" || len(link.Attributes) != 0 || string(link.AttributeFacts) != "[]" {
		t.Fatal("bookmark leaked old evidence", link)
	}
	s.refresh("succeeded")
	next := compare("replaced", 2)
	if changed := next["设置"]; changed == nil || changed.ID != old.ID || changed.Quality == "pending" ||
		changed.MarkdownBody == old.MarkdownBody {
		t.Fatal("replacement lost its identity or retained the old body", next)
	}
}

func TestDirectorySummarizesCurrentEntities(t *testing.T) {
	s := example(t)
	product, guide := productGuide(s)
	s.source("FineBI", "商业智能", product, map[string]string{"versions": "R2"})
	for _, name := range []string{"查询", "报表"} {
		s.source(name, "操作说明", guide, map[string]string{"belongs": "BI"})
	}
	s.refresh("succeeded")
	target := s.read("products/finebi.md")
	ctx := t.Context()
	brief := func(expected int32) {
		t.Helper()
		dir, err := s.work.BrowseDirectory(ctx, &wiki.BrowseDirectoryRequest{SpaceId: s.space})
		checkCall(t, err)
		if dir.Total != 3 || len(dir.Items) != 0 || len(dir.Groups) != 2 {
			t.Fatal(dir)
		}
		for _, group := range dir.Groups {
			if len(group.Recent) > 0 {
				t.Fatal("unbounded response", group)
			}
		}
		if expected == 0 {
			if len(dir.FrequentEntities) != 0 {
				t.Fatal(dir)
			}
			return
		}
		if len(dir.FrequentEntities) != 1 {
			t.Fatal(dir)
		}
		first := dir.FrequentEntities[0]
		if first.TopicId != target.TopicId || first.Title != target.Title || first.PageKey != target.PageKey || first.ReferringPages != expected {
			t.Fatal(first)
		}
	}
	brief(2)
	checkCall(t, s.Q(ctx).NewLink(ctx, queries.NewLinkParams{
		SpaceID: s.space, FromKey: "guides/查询.md",
		ToKey: target.PageKey, Kind: "inline",
	}))
	checkCall(t, s.Q(ctx).NewLink(ctx, queries.NewLinkParams{
		SpaceID: s.space, FromKey: target.PageKey,
		ToKey: target.PageKey, Kind: "inline",
	}))
	brief(2)
	hold := func(key string) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, "UPDATE wiki_pages SET quality='pending' WHERE space_id=? AND page_key=?", s.space, key)
		checkCall(t, err)
	}
	hold("guides/查询.md")
	brief(1)
	hold(target.PageKey)
	brief(0)
}

func TestDeliveryRequiresReadablePermissionEpoch(t *testing.T) {
	s := example(t)
	ctx, token, _ := s.editorSession()
	request := &pb.BrowseDirectoryRequest{SpaceId: s.space}
	grant := s.accountRequest(token, request)
	checkCall(t, checkDelivery(s.work, grant, request.ProtoReflect()))
	_, err := s.db.ExecContext(ctx, "DELETE FROM publication_fences WHERE space_id=?", s.space)
	checkCall(t, err)
	if err := checkDelivery(s.work, grant, request.ProtoReflect()); kerrors.Code(err) != 403 {
		t.Fatalf("missing permission snapshot yielded %v", err)
	}
}
