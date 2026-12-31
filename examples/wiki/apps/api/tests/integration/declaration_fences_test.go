package integration

import (
	"strings"
	"testing"
)

func TestMisplacedCounterevidenceBlocksDelivery(t *testing.T) {
	s := example(t)
	_, support, topic := s.textQuestion()
	query := switchRequest(topic, "R2")
	query.SourceId = support.ID.String()
	s.decision(query, "certain", "开")
	block := factBlock(switchClaim(topic, "R2", "关"))
	doc := s.source("补充", "适用状态有变化\n  "+block, nil, nil)
	_, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)
	s.decision(query, "pending", "")
	s.refresh("failed")
	s.decision(query, "pending", "")

	// Clearing the projection and diagnostic must not conceal a rival.
	for _, fence := range []string{"~~~", "```` ", "```\t"} {
		doc.Config["content"] = strings.ReplaceAll(block, "```", fence)
		rev := s.saveAndSync(doc)
		s.decision(query, "pending", "")
		result, err := s.db.ExecContext(t.Context(), `UPDATE source_declarations SET payload='[]',issue=''
			WHERE source_id=? AND cursor=? AND issue<>''`, doc.ID.String(), rev)
		checkCall(t, err)
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			t.Fatalf("expected one recorded problem for %q, got %d: %v", fence, n, err)
		}
		s.decision(query, "pending", "")
		issues := s.findings("parse_error")
		if len(issues) != 1 || issues[0].SourceId != doc.ID.String() || !strings.Contains(issues[0].Detail, "单独成段") {
			t.Fatalf("missing diagnosis for %q: %s", fence, jsonString(issues))
		}
	}
	s.refresh("failed")
	doc.Config["content"] = "适用状态有变化\n\n" + block
	s.saveAndSync(doc)
	s.decision(query, "conflict", "")
	s.refresh("succeeded")
	s.decision(query, "conflict", "")
}

func TestGovernanceFindsOnlyAlternateDeclarationFence(t *testing.T) {
	s := example(t)
	doc := s.source("核对", "~~~ ares-facts\n[]\n~~~", nil, nil)
	_, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
	checkCall(t, err)
	issues := s.findings("parse_error")
	if len(issues) != 1 || issues[0].SourceId != doc.ID.String() {
		t.Fatalf("governance requires an unrelated canonical declaration: %s", jsonString(issues))
	}
}
