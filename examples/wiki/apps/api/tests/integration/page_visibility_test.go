package integration

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
)

func checkDirectoryVisibility(s scenario, key string, expected bool) {
	s.Helper()
	ctx := s.Context()
	summary, err := s.work.BrowseDirectory(ctx, &wiki.BrowseDirectoryRequest{SpaceId: s.space, IncludeRecent: true})
	checkCall(s.T, err)
	all, err := s.work.BrowseDirectory(ctx, &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "*", Limit: 100})
	checkCall(s.T, err)
	var recent []*wiki.PageListing
	for _, g := range summary.Groups {
		recent = append(recent, g.Recent...)
	}
	match := func(p *wiki.PageListing) bool { return p.PageKey == key }
	// s.pages() deliberately accesses the compiler repository, which keeps
	// pending material for reconciliation. Exercise the public list here.
	pages, err := s.listWikiPages(ctx, aipquery.ListScope("space_id", s.space))
	checkCall(s.T, err)
	contains := slices.ContainsFunc(pages, func(p *domain.WikiPage) bool { return p.PageKey == key })
	if all.Total != summary.Total || int(all.Total) != len(pages) || len(all.Items) != len(pages) ||
		slices.ContainsFunc(all.Items, match) != expected || slices.ContainsFunc(recent, match) != expected || contains != expected {
		s.Fatalf("visibility of %s should be %v: all=%d/%d found=%v recent=%v listed=%d found=%v", key, expected, all.Total, summary.Total, slices.ContainsFunc(all.Items, match), slices.ContainsFunc(recent, match), len(pages), contains)
	}
}

// Real connector synchronization against a local HTTP tenant. A root
// selects only its own active mirrors, even when another source quotes
// the same exact code. A known conflicting revision hides stale listings.
func TestConnectorRootSearchAndDirectoryHold(t *testing.T) {
	s := example(t)
	var fixture revisionFixture
	root := fixture.connect(s)
	s.source("独立记录", "FILE_779", nil, nil)
	s.refresh("succeeded")
	file := s.remote(root)["attachment:5"]
	key := "sources/" + file.SourceId
	assert := func(want bool) {
		t.Helper()
		checkDirectoryVisibility(s, key, want)
		h := s.query(&retrieve.SearchKnowledgeRequest{SourceId: root.ID.String(), Query: "FILE_779"})
		if (len(h.WikiHits) > 0) != want || (len(h.RawHits) > 0) != want {
			t.Fatal("connector selection", want, h)
		}
		for _, src := range h.ResolvedSources {
			if src.SourceId != file.SourceId {
				t.Fatal("root exposed an unrelated original", src)
			}
		}
	}
	assert(true)
	fixture.fileChanged.Store(true)
	// KMS lists attachment metadata only. An explicit full sync fetches
	// and verifies the bytes even when the reported revision is unchanged.
	if _, _, err := s.work.Sync(t.Context(), root.ID.String(), true); err == nil {
		t.Fatal("provider changed file at same revision")
	}
	assert(false)
	if page := s.read(key); page.Quality != "pending" || page.Title == "附件.txt" || len(page.Entries) > 0 || page.Summary != "" {
		t.Fatal("pending shell disclosed stale content", page)
	}
	if other := s.query(&retrieve.SearchKnowledgeRequest{Query: "FILE_779"}); len(other.RawHits) != 1 || other.RawHits[0].SourceId == file.SourceId {
		t.Fatal("independent source lost", other)
	}
	fixture.fileChanged.Store(false)
	s.pullCount(root, 0)
	assert(true)
}

func setVisibilityHold(s scenario, id string, active bool) {
	s.Helper()
	if active {
		checkCall(s.T, s.Q(s.Context()).OpenObligation(s.Context(), queries.OpenObligationParams{
			SpaceID: s.space, SourceID: id, DocumentID: id,
			Revision: "next", Attempt: "input",
			TopicID: "", Detail: "等待下一批原件",
		}))
	} else {
		checkCall(s.T, s.Q(s.Context()).CloseObligation(s.Context(), queries.CloseObligationParams{
			SpaceID: s.space, SourceID: id, DocumentID: id,
			Revision: "next", Attempt: "input",
			TopicID: "",
		}))
	}
}

func TestDirectoryJointGroupAndAlternatives(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "指南", SchemaKey: "guides"})
	a := s.source("甲", "SOURCE_601", kind, map[string]string{"topic": "程序"})
	b := s.source("乙", "SOURCE_601", kind, map[string]string{"topic": "程序"})
	const key = "guides/程序.md"
	s.source("入口", "访问 [[wiki:"+key+"|配置]]", kind, nil)
	s.refresh("succeeded")
	page := s.read(key)
	if len(page.Entries) != 1 || len(page.Entries[0].Support) != 2 {
		t.Fatal("need independent witnesses", page)
	}
	// Inject a valid frozen joint group in place of the compiler's two
	// independent groups. The union of reference IDs does not change.
	independent := page.Entries[0].Support
	replace := func(groups []*wiki.EvidenceGroup) {
		t.Helper()
		page.Entries[0].Support = groups
		wire, err := json.Marshal(page.Entries)
		checkCall(t, err)
		_, err = s.db.ExecContext(t.Context(), "UPDATE wiki_pages SET entries=? WHERE id=?", string(wire), page.Id)
		checkCall(t, err)
	}
	assert := func(want bool) {
		t.Helper()
		checkDirectoryVisibility(s, key, want)
		incoming, err := s.work.BrowseDirectory(t.Context(), &wiki.BrowseDirectoryRequest{SpaceId: s.space, LinkedTo: key})
		checkCall(t, err)
		graph, err := s.work.GraphEdges(t.Context(), s.space)
		checkCall(t, err)
		raw, err := s.work.ReadRawSource(t.Context(), &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: b.ID.String(), Anchor: "p1"})
		checkCall(t, err)
		if (incoming.Total > 0) != want || (len(graph) > 0) != want || slices.Contains(raw.CitedBy, key) != want {
			t.Fatal("inconsistent graph or backlinks", want, incoming, graph, raw.CitedBy)
		}
		if visible := s.query(&retrieve.SearchKnowledgeRequest{Query: "SOURCE_601"}); (len(visible.WikiHits) > 0) != want {
			t.Fatal("inconsistent search visibility", want, visible)
		}
	}
	setVisibilityHold(s, a.ID.String(), true)
	assert(true)
	if retained := s.read(key); len(retained.SourceRefs) != 1 || !strings.HasPrefix(retained.SourceRefs[0], b.ID.String()+"@") {
		t.Fatal("independent observation lost", retained)
	}
	replace([]*wiki.EvidenceGroup{{Required: page.SourceRefs, Excerpt: page.Entries[0].Text}})
	assert(false)
	if got := s.read("guides/入口.md"); strings.Contains(got.MarkdownBody, key) {
		t.Fatal("hidden page still navigable", got)
	}
	replace(independent)
	assert(true)
	setVisibilityHold(s, a.ID.String(), false)
	if recovered := s.read(key); len(recovered.SourceRefs) != 2 {
		t.Fatal("did not recover", recovered)
	}
}

func TestDirectoryKeepsIndependentlyScopedStep(t *testing.T) {
	s := example(t)
	_, bi := productScopes(s)
	biKey := ""
	for _, p := range s.pages() {
		if p.SchemaId != bi.Config["schema_id"] {
			continue
		}
		for _, ref := range p.SourceRefs {
			id, _, _ := strings.Cut(ref, "@")
			if id == bi.ID.String() {
				biKey = p.PageKey
			}
		}
	}
	probe := &retrieve.SearchKnowledgeRequest{Query: "ERR_002", Subject: "FR", Conditions: map[string]string{"edition": "6.1.4+", "deploy": "公有云"}}
	before := s.query(probe)
	if len(before.WikiHits) != 1 || before.WikiHits[0].Subject == "" || biKey == "" {
		t.Fatal("missing catalog setup", before, biKey)
	}
	frKey, key := before.WikiHits[0].Subject, before.WikiHits[0].PageKey
	setVisibilityHold(s, bi.ID.String(), true)
	checkDirectoryVisibility(s, biKey, false)
	checkDirectoryVisibility(s, key, true)
	page := s.read(key)
	if len(page.Entries) != 1 || len(page.Entries[0].Scopes) != 1 ||
		page.Entries[0].Scopes[0].Subject != frKey || strings.Contains(page.Attributes["belongs"], biKey) {
		t.Fatal("a missing catalog exposed a step or erased another subject", page)
	}
	h := s.query(probe)
	if len(h.WikiHits) != 1 || h.WikiHits[0].Subject != frKey {
		t.Fatal("independent subject lost", h)
	}
	graph, err := s.work.GraphEdges(t.Context(), s.space)
	checkCall(t, err)
	found := false
	for _, e := range graph {
		if e.To == biKey {
			t.Fatal("stale target in relation", e)
		}
		found = found || e.From == key && e.To == frKey && e.Kind == "relation"
	}
	if !found {
		t.Fatal("lost unaffected relation", graph)
	}
	setVisibilityHold(s, bi.ID.String(), false)
	if len(s.read(key).Entries) != 2 {
		t.Fatal("scope did not recover")
	}
}
