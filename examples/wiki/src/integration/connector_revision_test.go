package integration

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/ingest"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	queries "example.com/wiki/internal/queries"
)

// The transport is simulated; the connector, parser, original object store,
// obligations, lineage checks, search and publication are the real pipeline.
type revisionFixture struct {
	pageChanged, fileChanged, changeOnConfirm atomic.Bool
	pages, files, version                     atomic.Int32
}

func (m *revisionFixture) connect(s scenario) *gen.Source {
	s.Helper()
	m.version.Store(9)
	remote := tenant(s.T, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/rest/api/content":
			text := "BODY_779"
			if m.pages.Add(1) == 2 && m.changeOnConfirm.Load() || m.pageChanged.Load() {
				text = "EDITED_881"
			}
			fmt.Fprintf(w, `{"start":0,"results":[{"id":"4","title":"说明书","version":{"number":%d},"body":{"view":{"value":"<p>%s</p>"}}}]}`, m.version.Load(), text)
		case "/wiki/rest/api/content/4/child/attachment":
			fmt.Fprint(w, `{"start":0,"results":[{"id":"5","title":"附件.txt","version":{"number":9},"_links":{"download":"/wiki/files/5"}}]}`)
		case "/wiki/files/5":
			m.files.Add(1)
			if m.fileChanged.Load() {
				fmt.Fprint(w, "EDITED_882")
			} else {
				fmt.Fprint(w, "FILE_779")
			}
		default:
			s.Errorf("unexpected request %q", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	return s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
}

func TestReparseKeepsSourceIdentityAndRevision(t *testing.T) {
	for _, parser := range []string{"wiki-parser/1", "wiki-parser/2", "wiki-parser/3"} {
		t.Run(parser, func(t *testing.T) { checkReparse(t, parser) })
	}
}

func checkReparse(t *testing.T, parser string) {
	s := example(t)
	ctx := s.Context()
	var fixture revisionFixture
	root := fixture.connect(s)
	s.pullCount(root, 2)
	before := s.remote(root)
	old := before["attachment:5"]
	first, err := s.work.Read(ctx, s.space, old.SourceId, "")
	checkCall(t, err)
	// Restore the old parser metadata and a different projection for the
	// same immutable file. This is independent of its provider's ordinal.
	_, err = s.db.ExecContext(ctx, `UPDATE file_revisions SET parser=? WHERE source_id=?`, parser, old.SourceId)
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, `UPDATE observed_parses SET parser=?,digest='old-projection'
	WHERE source_id=? AND external_id=?`, parser, root.ID.String(), old.ExternalId)
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, s.statement(`UPDATE source_metadata SET attributes=json_set(attributes,'$."@file_hash"','old-signature')
	WHERE source_id=?`, `UPDATE source_metadata SET attributes=jsonb_set(attributes::jsonb,'{@file_hash}','"old-signature"')::text WHERE source_id=?`), old.SourceId)
	checkCall(t, err)
	fixture.fileChanged.Store(true)
	if _, _, err = s.work.Sync(ctx, root.ID.String(), false); err == nil {
		t.Fatal("parser upgrade admitted different bytes for the same revision")
	}
	if _, err = s.work.Read(ctx, s.space, old.SourceId, ""); err == nil {
		t.Fatal("ambiguous attachment was still current")
	}
	fixture.fileChanged.Store(false)
	s.pullCount(root, 1)
	s.pullCount(root, 0)
	after := s.remote(root)[old.ExternalId]
	current, err := s.work.Read(ctx, s.space, after.SourceId, "")
	checkCall(t, err)
	previous, err := s.work.Read(ctx, s.space, after.SourceId, first.Cursor)
	checkCall(t, err)
	if after.SourceId != old.SourceId || after.Version != old.Version || current.Cursor == first.Cursor ||
		previous.Content != first.Content || fixture.files.Load() != 3 {
		t.Fatal("unexpected identity, original or download count", after, fixture.files.Load())
	}
	var count int
	checkCall(t, s.db.QueryRowContext(ctx, `SELECT count(*) FROM observed_parses
	WHERE source_id=? AND external_id=? AND revision=? AND parser IN (?,?)`, root.ID.String(), old.ExternalId, old.Version, parser, ingest.Revision).Scan(&count))
	if count != 2 {
		t.Fatal("parser-specific observations were not preserved", count)
	}
}

func fixtureCopy(s scenario, source biz.Snapshot, title string) biz.Snapshot {
	s.Helper()
	ctx := s.editorContext()
	id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: title, Kind: "doc"}, false, document.New().Append(title))
	checkCall(s.T, err)
	doc, err := s.work.Read(ctx, s.space, id, "")
	checkCall(s.T, err)
	checkCall(s.T, s.Q(ctx).NewCase(ctx, queries.NewCaseParams{
		SpaceID: s.space, Origin: "legacy",
		CaseID: id, ItemID: id,
	}))
	refs := jsonString([]string{source.ID + "@" + source.Cursor + "#p1"})
	err = s.writeCaseRefs(ctx, refs, id, doc.Cursor)
	checkCall(s.T, err)
	return doc
}

func assertCurrentMirror(s scenario, doc biz.Snapshot, code string, visible bool) {
	s.Helper()
	_, err := s.work.Read(s.Context(), s.space, doc.ID, "")
	result := s.query(&retrieve.SearchKnowledgeRequest{Query: code, SourceId: doc.ID})
	if (err == nil) != visible || (len(result.RawHits)+len(result.WikiHits) > 0) != visible {
		s.Fatalf("%s current=%v read=%v result=%+v", code, visible, err, result)
	}
}

func TestSameRevisionConflictHoldsOriginalAndCopies(t *testing.T) {
	for _, external := range []string{"page:4", "attachment:5"} {
		t.Run(external, func(t *testing.T) {
			exerciseMirrorConflict(t, external)
		})
	}
}

func exerciseMirrorConflict(t *testing.T, external string) {
	s := example(t)
	var fixture revisionFixture
	root := fixture.connect(s)
	s.pullCount(root, 2)
	previous := s.remote(root)[external]
	doc, err := s.work.Read(t.Context(), s.space, previous.SourceId, "")
	checkCall(t, err)
	first := fixtureCopy(s, doc, "COPY_779")
	relay := fixtureCopy(s, first, "RELAY_779")
	s.refresh("succeeded")
	assert := func(visible bool) {
		t.Helper()
		assertCurrentMirror(s, doc, doc.Content, visible)
		assertCurrentMirror(s, first, first.Name, visible)
		assertCurrentMirror(s, relay, relay.Name, visible)
	}
	assert(true)
	changed := &fixture.pageChanged
	if external == "attachment:5" {
		changed = &fixture.fileChanged
	}
	changed.Store(true)
	for attempt := range 2 {
		// KMS sends the body with the listing. Attachments are
		// fetched on a full scan and retried on subsequent scans.
		full := attempt == 0 && external == "attachment:5"
		if _, _, err = s.work.Sync(t.Context(), root.ID.String(), full); err == nil {
			t.Fatal("conflicting original was accepted")
		}
		assert(false)
		if attempt == 0 {
			// The durable obligation must force a body retry even when
			// the bounded issue list no longer contains this document.
			_, err = s.db.ExecContext(t.Context(), "DELETE FROM connector_issues WHERE parent_id=?", root.ID.String())
			checkCall(t, err)
		}
		prior, err := s.work.Read(t.Context(), s.space, previous.SourceId, doc.Cursor)
		checkCall(t, err)
		if prior.Content != doc.Content {
			t.Fatal("immutable prior original changed")
		}
	}
	changed.Store(false)
	s.pullCount(root, 0)
	assert(true)
}

func TestSameRevisionChangedAtConfirmation(t *testing.T) {
	s := example(t)
	var fixture revisionFixture
	fixture.changeOnConfirm.Store(true)
	root := fixture.connect(s)
	if _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
		t.Fatal("a changed body was accepted during confirmation")
	}
	id := s.remote(root)["page:4"].SourceId
	if _, err := s.work.Read(t.Context(), s.space, id, ""); err == nil {
		t.Fatal("unconfirmed body remained current")
	}
	fixture.pageChanged.Store(true)
	fixture.version.Store(10)
	s.pullCount(root, 1)
	current, err := s.work.Read(t.Context(), s.space, id, "")
	checkCall(t, err)
	if current.Content != "EDITED_881" {
		t.Fatal("new source revision failed to supersede conflict", current)
	}
}
