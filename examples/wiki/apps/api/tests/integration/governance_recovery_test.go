package integration

import (
	"maps"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
)

func TestGovernanceConnectorClearAndRecovery(t *testing.T) {
	s := example(t)
	ctx := t.Context()
	var remote revisionFixture
	root := remote.connect(s)
	s.pullCount(root, 2)
	peer, err := s.createSource(ctx, &domain.Source{SpaceId: s.space, SourceType: root.SourceType, Name: "另一个连接", Config: maps.Clone(root.Config)})
	checkCall(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO connector_issues(parent_id,external_id,detail) VALUES(?,'removed-101','同名原件')`, peer.ID.String())
	checkCall(t, err)
	// Model a large historical incident. The next complete provider walk no
	// longer contains any one of these failed documents.
	_, err = s.db.ExecContext(ctx, `WITH RECURSIVE seq(n) AS
	 (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<101)
	 INSERT INTO connector_issues(parent_id,external_id,detail)
	 SELECT ?,'removed-'||substr('000'||n,length('000'||n)-2),'旧文档故障' FROM seq`, root.ID.String())
	checkCall(t, err)
	state, err := s.work.DescribeConnector(ctx, &source.DescribeConnectorRequest{SpaceId: s.space, SourceId: root.ID.String()})
	checkCall(t, err)
	if len(state.Issues) != 100 || len(s.findings("document_error")) != 102 {
		t.Fatal("the preview and complete inventory have different scopes")
	}
	s.pullCount(root, 0)
	if left := s.findings("document_error"); len(left) != 1 || left[0].SourceId != peer.ID.String() {
		t.Fatal("cleared an unrelated source or retained a recovered one", left)
	}
	checkCall(t, s.deleteSource(ctx, peer.ID))
	if left := s.findings("document_error"); len(left) > 0 {
		t.Fatal("did not clear the last failed document", left)
	}

	// Opening fails before the first page is read. Restoring the connection
	// can succeed without a new remote document or cursor.
	t.Setenv("WIKI_PULL_TOKEN", "")
	if _, _, err = s.work.Sync(ctx, root.ID.String(), false); err == nil {
		t.Fatal("missing provider configuration accepted")
	}
	issues := s.findings("source_sync_failed")
	if len(issues) != 1 || issues[0].SourceId != root.ID.String() || strings.Contains(issues[0].Detail, "sample-access") {
		t.Fatal(issues)
	}
	s.refresh("partial")
	t.Setenv("WIKI_PULL_TOKEN", "sample-access")
	s.pullCount(root, 0)
	if left := s.findings("source_sync_failed"); len(left) > 0 {
		t.Fatal("manual recovery should take precedence over the failed run", left)
	}
}
