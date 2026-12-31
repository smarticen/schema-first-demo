package integration

import (
	"errors"
	"maps"
	"strings"
	"testing"

	api "example.com/wiki/api/source/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	refresh "example.com/wiki/internal/domain/contracts/refresh"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/service"
)

// The provider is simulated. Keep the generated service in this path so a
// missing Get/List override, or filtering only after pagination, fails here.
func TestSourceVisibilityDuringProviderReview(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	var remote revisionFixture
	root := remote.connect(s)
	s.pullCount(root, 2)
	s.refresh("succeeded")
	ids := s.remote(root)
	file, page := ids["attachment:5"], ids["page:4"]
	service := service.NewSourceService(s.deps.Source, s.work)
	before, err := service.PreviewWithdrawal(ctx, &api.PreviewWithdrawalRequest{SpaceId: s.space, SourceId: root.ID.String()})
	checkCall(t, err)
	if before.Documents != 2 || before.Pages != 2 || before.Entries < 2 {
		t.Fatal(before)
	}
	checkCall(t, s.Q(ctx).OpenObligation(ctx, queries.OpenObligationParams{
		SpaceID: s.space, SourceID: root.ID.String(), DocumentID: file.ExternalId,
		Revision: "", Attempt: "access:preview",
		TopicID: "", Detail: "核对权限",
	}))
	_, err = s.db.ExecContext(ctx, `INSERT INTO connector_issues(parent_id,external_id,detail) VALUES(?,?,'附件.txt')`, root.ID.String(), file.ExternalId)
	checkCall(t, err)
	assertSourceInventory(s, root.ID.String(), page.SourceId)
	assertHeldSourceHistory(s, file.SourceId)
	if _, err = service.GetSource(ctx, &api.GetSourceRequest{Id: file.SourceId}); !errors.Is(err, domain.ErrSourceNotFound) {
		t.Fatal("suspended metadata remained readable", err)
	}
	if _, err = service.PreviewWithdrawal(ctx, &api.PreviewWithdrawalRequest{SpaceId: s.space, SourceId: file.SourceId}); !errors.Is(err, domain.ErrSourceNotFound) {
		t.Fatal("suspended preview remained readable", err)
	}
	state, err := service.DescribeConnector(ctx, &api.DescribeConnectorRequest{SpaceId: s.space, SourceId: root.ID.String()})
	checkCall(t, err)
	if len(state.Items) != 1 || state.Items[0].SourceId != page.SourceId || len(state.Issues) != 0 {
		t.Fatal(state)
	}
	assertHeldSourcePreview(s, root.ID.String(), file.ExternalId)
	raw, err := s.deps.Source.ListSources(ctx, aipquery.ListScope("space_id", s.space))
	checkCall(t, err)
	if len(raw) != 3 {
		t.Fatal("internal ownership list lost the held source", raw)
	}
	checkCall(t, s.deleteSource(ctx, root.ID))
	raw, err = s.deps.Source.ListSources(ctx, aipquery.ListScope("space_id", s.space))
	checkCall(t, err)
	if len(raw) != 0 || len(s.pages()) != 0 {
		t.Fatal("root withdrawal left suspended originals or pages", raw)
	}
}

func assertHeldSourceHistory(s scenario, file string) {
	s.Helper()
	ctx := s.Context()
	svc := service.NewSourceService(s.deps.Source, s.work)
	if _, err := svc.ClassifyDocument(ctx, &api.ClassifyDocumentRequest{SpaceId: s.space, SourceId: file, BaseVersion: "stale"}); !errors.Is(err, domain.ErrSourceNotFound) {
		s.Fatal("checked the revision of an inaccessible document", err)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE refresh_runs SET error_summary='附件.txt' WHERE space_id=?`, s.space)
	checkCall(s.T, err)
	out, err := s.work.ListRefreshRuns(ctx, &refresh.ListRefreshRunsRequest{SpaceId: s.space})
	checkCall(s.T, err)
	if len(out.Runs) == 0 || strings.Contains(out.Runs[0].ErrorSummary, "附件.txt") || out.Runs[0].ErrorSummary == "" {
		s.Fatal(out)
	}
	internal, err := s.work.History(ctx, s.space, 1)
	checkCall(s.T, err)
	if len(internal) == 0 || internal[0].Reason != "附件.txt" {
		s.Fatal("overwrote original diagnostic", internal)
	}
}

func assertSourceInventory(s scenario, names ...string) {
	s.Helper()
	svc := service.NewSourceService(s.deps.Source, s.work)
	req := &api.ListSourcesRequest{SpaceId: s.space, PageSize: 1, OrderBy: "name desc"}
	want, got := map[string]bool{}, map[string]bool{}
	for _, name := range names {
		want[name] = true
	}
	for i := 0; i <= len(names); i++ {
		page, err := svc.ListSources(s.Context(), req)
		checkCall(s.T, err)
		if len(page.Sources) != 1 || got[page.Sources[0].Id] {
			s.Fatal("invalid visible page", page)
		}
		got[page.Sources[0].Id] = true
		if page.NextPageToken == "" {
			break
		}
		req.PageToken = page.NextPageToken
	}
	if !maps.Equal(got, want) {
		s.Fatalf("visible IDs %v, want %v", got, want)
	}
}

func assertHeldSourcePreview(s scenario, root, external string) {
	s.Helper()
	svc := service.NewSourceService(s.deps.Source, s.work)
	preview, err := svc.PreviewWithdrawal(s.Context(), &api.PreviewWithdrawalRequest{SpaceId: s.space, SourceId: root})
	checkCall(s.T, err)
	if preview.Documents != 1 || preview.Pages != 1 || preview.Entries != 1 || len(preview.AffectedTitles) != 1 || strings.Contains(preview.AffectedTitles[0], "附件") {
		s.Fatal(preview)
	}
	issues := s.findings("source_sync_failed")
	if len(issues) != 1 || issues[0].SourceId != root || strings.Contains(issues[0].Detail, external) || strings.Contains(issues[0].Detail, "附件") {
		s.Fatal(issues)
	}
	if items := s.findings("document_error"); len(items) != 0 {
		s.Fatal("leaked a suspended diagnostic", items)
	}
}
