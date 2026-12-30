package integration

import (
	"slices"
	"testing"

	pb "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Hold a fully populated response before the transport's final access check.
func (s scenario) heldLibrary(token, id string) func(bool) {
	s.Helper()
	req := &pb.ListLibraryRequest{SpaceId: s.space}
	ctx := s.accountRequest(token, req)
	out, err := s.work.ListLibrary(ctx, &wiki.ListLibraryRequest{SpaceId: s.space})
	checkCall(s.T, err)
	if !slices.ContainsFunc(out.Items, func(item *wiki.LibraryItem) bool { return item.Id == id }) {
		s.Fatal("missing item in captured inventory", id)
	}
	return func(want bool) {
		s.Helper()
		err := checkDelivery(s.work, ctx, req.ProtoReflect())
		if (err == nil) != want {
			s.Fatalf("inventory delivery for %s: want allowed=%t, got %v", id, want, err)
		}
	}
}

func TestLiveLibraryDeliveryChecksIDs(t *testing.T) {
	s := example(t)
	ctx, token, session := s.editorSession()
	create := func(title string) string {
		t.Helper()
		id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: title, Kind: "doc"}, false, nil)
		checkCall(t, err)
		return id
	}
	remove := func(id string) {
		t.Helper()
		_, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: id}, true, nil)
		checkCall(t, err)
	}
	const title = "交接记录"
	id := create(title)
	held := s.heldLibrary(token, id)
	key := realtime.Key{Space: s.space, ID: id}
	grant, err := s.Access(ctx, key, session)
	checkCall(t, err)
	checkCall(t, s.Commit(ctx, key, session, grant, document.New().Append("普通编辑")))
	held(true)
	s.complete(id)
	held(true)
	other := create("另一份交接")
	held(true)
	remove(other)
	held(true)

	remove(id)
	held(false)
	replacement := create(title)
	if replacement == id {
		t.Fatal("same-title recreation reused a deleted ID")
	}
	held(false)
	fresh := s.heldLibrary(token, replacement)
	fresh(true)
	email := biz.User(ctx).Email
	_, err = s.db.ExecContext(ctx, "DELETE FROM members WHERE space_id=? AND email=?", s.space, email)
	checkCall(t, err)
	fresh(false)
	_, err = s.db.ExecContext(ctx, "INSERT INTO members VALUES(?,?,'editor')", s.space, email)
	checkCall(t, err)
	fresh(false)
	s.heldLibrary(token, replacement)(true)
}
