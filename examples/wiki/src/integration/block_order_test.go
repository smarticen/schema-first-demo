package integration

import (
	"testing"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/reearth/ygo/crdt"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// An older editor sees ABC and a newer one sees CAB despite their identical
// Yjs snapshots. Neither is allowed to freeze an order it never displayed.
func TestLiveOrderRequiresVisibleIDs(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	replica := document.New()
	const original = "甲 ORDER_937\n乙\n丙"
	const moved = "丙\n甲 ORDER_937\n乙"
	initial := replica.Append(original)
	physical, err := replica.Lines()
	checkCall(t, err)
	a, b, c := physical[0].ID, physical[1].ID, physical[2].ID
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: "交接次序"}, false, initial)
	checkCall(t, err)
	before, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	edit := crdt.New()
	document.BindRoots(edit)
	checkCall(t, crdt.ApplyUpdateV1(edit, initial, nil))
	log, flags := edit.GetArray("order-v1"), edit.GetMap("moved-v1")
	syncEdit := func(name string, fn func(*crdt.Transaction)) {
		t.Helper()
		vector := edit.StateVector()
		edit.Transact(fn)
		update := crdt.EncodeStateAsUpdateV1(edit, vector)
		_, err := s.work.SyncDocument(ctx, &wiki.SyncDocumentRequest{SpaceId: s.space, Id: id, Mutation: name, Payload: update, Peer: &wiki.Collaborator{Client: "moving"}})
		checkCall(t, err)
	}
	syncEdit("move", func(txn *crdt.Transaction) {
		log.Push(txn, []any{[]any{"add", "", a, b, c}, []any{"move", "", c, "first"}})
		flags.Set(txn, "first", true)
	})
	status, err := s.work.DocumentStatus(ctx, &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(t, err)
	if !status.SupportsBlockOrder || !status.Dirty || status.Version != before.Cursor {
		t.Fatal("movement did not stay in the draft")
	}
	click := s.observed(id)
	for _, seen := range [][]string{nil, {a, b, c}, {c, b}, {c, a, a}, {c, b, a}} {
		click.OrderedIds = seen
		if _, err = s.work.SaveCompleteDocument(ctx, click); !kerrors.IsConflict(err) {
			t.Fatalf("accepted an unseen order %v: %v", seen, err)
		}
	}
	old, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if before.Cursor != old.Cursor || old.Content != original {
		t.Fatal("changed an original before confirmation", old)
	}
	checkSearch := func(version, content string) {
		t.Helper()
		hits := s.query(&retrieve.SearchKnowledgeRequest{Query: "ORDER_937"})
		if len(hits.RawHits) != 1 || hits.RawHits[0].SourceId != id || hits.RawHits[0].Version != version {
			t.Fatal("unexpected search revision", hits.RawHits)
		}
		raw, err := s.work.ReadRawSource(ctx, &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: id, Version: hits.RawHits[0].Version})
		checkCall(t, err)
		if raw.Content != content {
			t.Fatalf("a search result led to %q, want %q", raw.Content, content)
		}
	}
	checkSearch(before.Cursor, original)
	click.OrderedIds = []string{c, a, b}
	saved, err := s.work.SaveCompleteDocument(ctx, click)
	checkCall(t, err)
	current, err := s.work.Read(ctx, s.space, id, "")
	checkCall(t, err)
	if current.Cursor != saved.Version || current.Content != moved || current.Attributes["@entry.p1.0"] != c || current.Attributes["@entry.p1.1"] != a {
		t.Fatal("original order or stable block references changed", current)
	}
	checkSearch(saved.Version, moved)
	syncEdit("undo", func(txn *crdt.Transaction) { flags.Delete(txn, "first") })
	// The order now agrees with legacy readers again. A missing witness
	// is safe even though the inactive operation is still in the log.
	checkSearch(saved.Version, moved)
	version := s.complete(id)
	checkSearch(version, original)
	if version == before.Cursor || version == saved.Version {
		t.Fatal("reused a previous revision")
	}
	prior, err := s.work.Read(ctx, s.space, id, saved.Version)
	checkCall(t, err)
	if prior.Content != current.Content {
		t.Fatal("undo rewrote a completed revision")
	}
}
