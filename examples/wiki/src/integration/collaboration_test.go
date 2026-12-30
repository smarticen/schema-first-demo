package integration

import (
	"context"
	_ "embed"
	"encoding/json"
	"testing"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	retrieval "example.com/wiki/internal/biz/contracts/retrieval"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

//go:embed testdata/updates.json
var browserUpdates []byte

func (s scenario) editorContext() context.Context {
	s.Helper()
	const email = "collaborator@example.org"
	_, err := s.db.ExecContext(s.Context(), "INSERT INTO members(space_id,email,role) VALUES(?,?,'editor') ON CONFLICT DO NOTHING", s.space, email)
	checkCall(s.T, err)
	return biz.WithUser(s.Context(), biz.Account{Email: email})
}

func (s scenario) observed(id string) *wiki.SaveCompleteDocumentRequest {
	s.Helper()
	state, err := s.work.DocumentStatus(s.editorContext(), &wiki.DocumentStatusRequest{SpaceId: s.space, Id: id})
	checkCall(s.T, err)
	return &wiki.SaveCompleteDocumentRequest{SpaceId: s.space, Id: id, Title: state.Title,
		BaseVersion: state.Version, Sequence: state.Sequence, Snapshot: state.Persisted}
}

func (s scenario) complete(id string) string {
	s.Helper()
	saved, err := s.work.SaveCompleteDocument(s.editorContext(), s.observed(id))
	checkCall(s.T, err)
	if saved.Version == "" {
		s.Fatal("no complete revision")
	}
	return saved.Version
}

func TestConcurrentBrowserEditsPublishOnce(t *testing.T) {
	var changes map[string][]byte
	checkCall(t, json.Unmarshal(browserUpdates, &changes))
	s := example(t)
	ctx := t.Context()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Kind: "doc", Title: "观测"}, false, changes["base"])
	checkCall(t, err)
	read := func() biz.Snapshot {
		snap, err := s.work.Read(ctx, s.space, id, "")
		checkCall(t, err)
		return snap
	}
	apply := func(key string, b []byte) error {
		_, err := s.work.ApplyChanges(ctx, biz.Mutation{Space: s.space, ID: id, Peer: biz.Presence{Client: key}, Key: key, Payload: b})
		return err
	}
	first := read()
	if first.Content != "月相🌙" {
		t.Fatalf("%+v", first)
	}
	s.refresh("succeeded")
	page := s.read("sources/" + id)
	checkCall(t, apply("right", changes["right"]))
	click := s.observed(id)
	checkCall(t, apply("left", changes["left"]))
	checkCall(t, apply("left", changes["left"]))
	if _, err = s.work.SaveCompleteDocument(s.editorContext(), click); err == nil {
		t.Fatal("a later edit was included in a stale save")
	}
	latest := s.observed(id)
	click.Sequence = latest.Sequence
	if _, err = s.work.SaveCompleteDocument(s.editorContext(), click); err == nil {
		t.Fatal("a matching sequence was accepted with a different Yjs snapshot")
	}
	if read().Cursor != first.Cursor {
		t.Fatal("draft entered the document store")
	}
	if h := s.query(&retrieval.SearchKnowledgeRequest{Query: "夜晚对照"}); len(h.RawHits) != 0 || len(h.WikiHits) != 0 {
		t.Fatal("draft in search", h)
	}
	if s.refresh("succeeded").Changed != 0 || s.read(page.PageKey).MarkdownBody != first.Content {
		t.Fatal("draft entered compilation")
	}
	s.complete(id)
	if _, err = s.work.SaveCompleteDocument(s.editorContext(), latest); err == nil {
		t.Fatal("a second complete save reused its old base revision")
	}
	saved := read()
	if saved.Content != "晴天记录月相🌙夜晚对照" || saved.Cursor == first.Cursor {
		t.Fatalf("%+v", saved)
	}
	if apply("left", changes["right"]) == nil || apply("bad", []byte{1}) == nil {
		t.Fatal("invalid delta accepted")
	}
	checkCall(t, apply("comment", changes["comment"]))
	var checkpoint []byte
	checkCall(t, s.db.QueryRowContext(ctx, "SELECT payload FROM library_checkpoints WHERE item_id=?", id).Scan(&checkpoint))
	replica := document.New()
	checkCall(t, replica.Apply(checkpoint))
	kept, err := replica.Contains(changes["comment"])
	checkCall(t, err)
	if !kept {
		t.Fatal("discussion lost from the durable draft")
	}
	if read().Cursor != saved.Cursor || s.complete(id) != saved.Cursor {
		t.Fatal("discussion or bad delta replaced document")
	}
	s.checkPublicationAfterCompleteSave(id, page, first, saved)
	_, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: id, Title: "月相报告"}, false, nil)
	checkCall(t, err)
	if read().Cursor != saved.Cursor {
		t.Fatal("editing library metadata implicitly committed a draft")
	}
	s.complete(id)
	if read().Name != "月相报告" || read().Content != saved.Content || read().Cursor == saved.Cursor {
		t.Fatal("rename failed")
	}
	_, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: id}, true, nil)
	checkCall(t, err)
	if _, err = s.work.Read(ctx, s.space, id, first.Cursor); err == nil {
		t.Fatal("revoked history is readable")
	}
	if len(s.pages()) != 0 {
		t.Fatal("stale Wiki after library removal")
	}
}

func (s scenario) checkPublicationAfterCompleteSave(id string, page *wiki.WikiPage, first, saved biz.Snapshot) {
	s.Helper()
	ctx := s.Context()
	if h := s.query(&retrieval.SearchKnowledgeRequest{Query: "夜晚对照"}); len(h.RawHits) != 1 || !h.RawHits[0].Fresh || len(h.WikiHits) != 0 {
		s.Fatal(h)
	}
	if h := s.query(&retrieval.SearchKnowledgeRequest{Query: "未核实评论"}); len(h.RawHits) != 0 {
		s.Fatal("comment indexed")
	}
	// The stored publication is frozen. Delivery immediately masks its stale
	// citation and text, without borrowing the newly saved original either.
	var frozen string
	checkCall(s.T, s.db.QueryRowContext(ctx, "SELECT markdown_body FROM wiki_pages WHERE id=?", page.Id).Scan(&frozen))
	if frozen != first.Content {
		s.Fatal("a document save rewrote the publication")
	}
	if current := s.read(page.PageKey); current.Quality != "pending" || current.MarkdownBody != "" || len(current.Entries)+len(current.SourceRefs) != 0 {
		s.Fatalf("stale observation still delivered %+v", current)
	}
	s.refresh("succeeded")
	current := s.read(page.PageKey)
	if current.Entries[0].Id != page.Entries[0].Id || current.MarkdownBody != saved.Content {
		s.Fatal(current)
	}
	old, err := s.work.Read(ctx, s.space, id, first.Cursor)
	checkCall(s.T, err)
	if old.Content != first.Content {
		s.Fatal("historical text changed")
	}
}
