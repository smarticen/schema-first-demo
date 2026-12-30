package integration

import (
	"fmt"
	"strings"
	"testing"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"

	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	queries "example.com/wiki/internal/queries"
)

// An explicit reference can name another revision of the same original.
// Verify the old paragraph against that revision, even if a newer document
// has fewer paragraphs. It cannot contribute to the delivered answer.
func TestSameSourceJointHistory(t *testing.T) {
	s := example(t)
	_, support, id := s.textQuestion()
	q := switchRequest(id, "R2")
	doc := s.source("校验", "首段\n\n旧修订独有段落", nil, nil)
	old, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)
	was := doc.ID.String() + "@" + old.Cursor + "#"
	update := func(body string, refs ...string) {
		t.Helper()
		claim := switchClaim(id, "R2", "关")
		doc.Config["content"] = body + factBlock(claim[:len(claim)-1]+`,"requires":`+jsonString(refs)+"}")
		s.saveAndSync(doc)
	}
	certain := func() {
		t.Helper()
		for _, ref := range s.decision(q, "certain", "开").Evidence {
			if !strings.HasPrefix(ref, support.ID.String()+"@") {
				t.Fatalf("delivered a withdrawn citation: %s", ref)
			}
		}
	}
	update("", was+"p2")
	certain()
	s.refresh("succeeded")
	certain()
	for _, group := range [][]string{
		{was + "p999"},
		{doc.ID.String() + "@unknown#p1"},
		{was + "p2", was + "p999"},
		{was + "p999", was + "p2"},
		{was + "p2", "p2"}, // the short form must exist in this revision
	} {
		update("", group...)
		s.decision(q, "pending", "")
		s.refresh("failed")
		s.decision(q, "pending", "")
	}
	update("当前修订的证据\n\n", "p1")
	s.decision(q, "conflict", "")
	s.refresh("succeeded")
	s.decision(q, "conflict", "")
}

// A structured declaration can reference an observation from another topic
// without importing its text into this page. Neither the old declaration nor
// the previous publication can keep that observation alive.
func TestCrossTopicEvidenceWithdrawal(t *testing.T) {
	s := example(t)
	model := switchType(s)
	support := s.source("仪表", "原始读数", model, nil)
	reading, _, err := s.work.Sync(t.Context(), support.ID.String(), false)
	checkCall(t, err)
	body := func(version string) string {
		claim := switchClaim("$page", "本地", "开")
		ref := support.ID.String() + "@" + version + "#p1"
		return factBlock(claim[:len(claim)-1] + fmt.Sprintf(`,"requires":[%q]}`, ref))
	}
	doc := s.source("阀门", body(reading.Cursor), model, nil)
	s.refresh("succeeded")
	key := "settings/阀门.md"
	topic := s.read(key).TopicId
	q := switchRequest(topic, "本地")
	assert := func(status, value string) {
		t.Helper()
		d := s.decision(q, status, value)
		if status == "certain" && len(d.Evidence) != 2 {
			t.Fatal("joint proof split", d)
		}
		for _, e := range s.read(key).Entries {
			for _, f := range e.Facts {
				if f.Key.TopicId == topic && f.Key.Primary.Text == "本地" {
					if f.Value != value || f.Status != status || len(f.Evidence) != len(d.Evidence) {
						t.Fatal("page and search diverged", f, d)
					}
					return
				}
			}
		}
		t.Fatal("published question disappeared before republication")
	}
	assert("certain", "开")
	support.Config["content"] = "重新标定"
	revised := s.saveAndSync(support)
	assert("unknown", "")
	doc.Config["content"] = body(revised)
	s.saveAndSync(doc)
	s.refresh("succeeded")
	assert("certain", "开")
	checkCall(t, s.deleteSource(t.Context(), support.ID))
	assert("unknown", "")
	s.refresh("succeeded")
	s.decision(q, "unknown", "")
}

// Simulate persisted case rows so the fixture can also exercise corruption
// and cycles that cannot be created through WriteCase.
func TestCaseTemporaryHoldAndCorruptChain(t *testing.T) {
	s := example(t)
	ctx := s.editorContext()
	create := func(title string) biz.Snapshot {
		id, err := s.work.SaveItem(ctx, s.space, biz.LibraryItem{Title: title, Kind: "doc"}, false, document.New().Append(title))
		checkCall(t, err)
		doc, err := s.work.Read(ctx, s.space, id, "")
		checkCall(t, err)
		return doc
	}
	root := create("ROOT_OBSERVATION")
	first := create("CASE_RECEIPT")
	relay := create("RELAY_EVIDENCE")
	for _, copy := range []biz.Snapshot{first, relay} {
		checkCall(t, s.Q(ctx).NewCase(ctx, queries.NewCaseParams{
			SpaceID: s.space, Origin: "legacy",
			CaseID: copy.ID, ItemID: copy.ID,
		}))
	}
	wire := func(doc biz.Snapshot, refs string) {
		err := s.writeCaseRefs(ctx, refs, doc.ID, doc.Cursor)
		checkCall(t, err)
	}
	ref := func(doc biz.Snapshot) string { return jsonString([]string{doc.ID + "@" + doc.Cursor + "#p1"}) }
	wire(first, ref(root))
	wire(relay, ref(first))
	s.refresh("succeeded")
	key := "sources/" + relay.ID
	assertPage := func(visible, historical bool) {
		t.Helper()
		_, latestErr := s.work.Read(ctx, s.space, relay.ID, "")
		_, historicalErr := s.work.Read(ctx, s.space, relay.ID, relay.Cursor)
		page := s.read(key)
		if (latestErr == nil) != visible || (historicalErr == nil) != historical ||
			(len(page.Entries) > 0) != visible || (page.MarkdownBody != "") != visible {
			t.Fatalf("delivery mismatch: latest=%v historical=%v page=%+v", latestErr, historicalErr, page)
		}
	}
	assertSearch := func(visible bool) {
		t.Helper()
		h := s.query(&retrieve.SearchKnowledgeRequest{Query: relay.Name, SourceId: relay.ID})
		if (len(h.RawHits)+len(h.WikiHits) > 0) != visible {
			t.Fatal("a pending copy or its references were disclosed", h)
		}
	}
	hold := func(active bool) {
		if active {
			checkCall(t, s.Q(ctx).OpenObligation(ctx, queries.OpenObligationParams{
				SpaceID: s.space, SourceID: root.ID, DocumentID: root.ID,
				Revision: "new", Attempt: "input",
				TopicID: "", Detail: "新版等待解析",
			}))
		} else {
			checkCall(t, s.Q(ctx).CloseObligation(ctx, queries.CloseObligationParams{
				SpaceID: s.space, SourceID: root.ID, DocumentID: root.ID,
				Revision: "new", Attempt: "input",
				TopicID: "",
			}))
		}
	}
	assertPage(true, true)
	assertSearch(true)
	hold(true)
	assertPage(false, true)
	assertSearch(false)
	hold(false)
	assertPage(true, true)
	assertSearch(true)
	for _, malformed := range []string{"[", "null", "{}", "[null]"} {
		wire(first, malformed)
		assertPage(false, false)
		assertSearch(false)
	}
	_, err := s.db.ExecContext(ctx, "UPDATE library_items SET completed_body='' WHERE id=?", first.ID)
	checkCall(t, err)
	// Old event digests do not prove that a missing upstream list was
	// deliberately empty. Check a broken marker and both missing markers.
	for _, attrs := range []string{`{}`, `{"@case":"false"}`, `{"@upstream":"[]"}`, `{"@case":"false","@upstream":"[]"}`} {
		_, err := s.db.ExecContext(ctx, "UPDATE source_metadata SET attributes=? WHERE source_id=? AND cursor=?", attrs, first.ID, first.Cursor)
		checkCall(t, err)
		if _, err = s.work.Read(ctx, s.space, first.ID, first.Cursor); err == nil {
			t.Fatalf("inconsistent case marker delivered historical source: %s", attrs)
		}
		if s.observed(first.ID).BaseVersion != first.Cursor {
			t.Fatal("legacy provenance loss hid the authorized collaborative draft")
		}
		assertPage(false, false)
		assertSearch(false)
	}
	wire(first, ref(relay))
	assertPage(false, false)
	assertSearch(false)
	wire(first, jsonString([]string{root.ID + "@" + root.Cursor + "#p99999"}))
	assertPage(false, false)
	assertSearch(false)
	wire(first, ref(root))
	_, err = s.db.ExecContext(ctx, "DELETE FROM case_documents WHERE item_id=?", first.ID)
	checkCall(t, err)
	assertPage(false, false)
	assertSearch(false)
	checkCall(t, s.Q(ctx).NewCase(ctx, queries.NewCaseParams{
		SpaceID: s.space, Origin: "legacy",
		CaseID: first.ID, ItemID: first.ID,
	}))
	assertPage(true, true)
	_, err = s.work.SaveItem(ctx, s.space, biz.LibraryItem{ID: root.ID}, true, nil)
	checkCall(t, err)
	if _, err = s.work.Read(ctx, s.space, relay.ID, relay.Cursor); err == nil || len(s.pages()) != 0 {
		t.Fatal("withdrawal left a published or historical copy")
	}
	assertSearch(false)
}

// A bad anchor remains an open obligation even when another member of the
// same group is known to be obsolete. Neither order may hide a rival.
func TestWithdrawnAnchorCannotMaskTypo(t *testing.T) {
	s := example(t)
	_, _, id := s.textQuestion()
	q := switchRequest(id, "R2")
	meter := s.source("测量记录", "只有这个段落", nil, nil)
	old, _, err := s.work.Sync(t.Context(), meter.ID.String(), false)
	checkCall(t, err)
	meter.Config["content"] = "新版记录\n\n第二段有效"
	current := s.saveAndSync(meter)
	ref := func(rev string) string { return meter.ID.String() + "@" + rev + "#" }
	was := ref(old.Cursor)
	rival := s.source("校验", "原稿", nil, nil)
	update := func(refs ...string) {
		t.Helper()
		claim := switchClaim(id, "R2", "关")
		rival.Config["content"] = factBlock(claim[:len(claim)-1] + `,"requires":` + jsonString(refs) + "}")
		s.saveAndSync(rival)
	}
	for _, group := range [][]string{
		{was + "p2"}, // this paragraph exists only in the newer revision
		{was + "p1", was + "p999"},
		{was + "p1", "no-such-source@x#p1"},
		{"no-such-source@x#p1", was + "p1"},
	} {
		update(group...)
		s.decision(q, "pending", "")
		s.refresh("failed")
		s.decision(q, "pending", "")
	}
	update(was+"p1", ref(current)+"p2")
	s.refresh("succeeded")
	s.decision(q, "certain", "开")
	update(ref(current) + "p2")
	s.decision(q, "conflict", "")
	checkCall(t, s.deleteSource(t.Context(), meter.ID))
	s.decision(q, "certain", "开")
	update(was + "p999")
	s.decision(q, "pending", "")
	s.refresh("failed")
}
