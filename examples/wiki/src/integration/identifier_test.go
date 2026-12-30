package integration

import (
	"strings"
	"testing"

	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func TestIdentifierRecall(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	t.Setenv("WIKI_EMBED_MODEL", "")
	checkIdentifierRecall(example(t), "fts5")
}

func TestPostgresIdentifierRecall(t *testing.T) {
	s, _ := projectionFixture(t, "", "")
	checkIdentifierRecall(s, "postgresql")
}

func checkIdentifierRecall(s scenario, mode string) {
	s.Helper()
	var ids []string
	for _, body := range []string{
		"处理 αERR_DEMO_01β 故障", "处理 ERR_DEMO_010 故障",
		"处理 ERR.DEMO.01 故障", "处理 ERR_DEMO_02 故障",
		"处理 αERR_01β 故障", "处理 ERR_010 故障", "处理 αERR_02β 故障",
	} {
		doc := s.source("原件", body, nil, nil)
		_, _, err := s.work.Sync(s.Context(), doc.ID.String(), false)
		checkCall(s.T, err)
		ids = append(ids, doc.ID.String())
	}
	for _, probe := range []struct {
		query string
		want  []int
	}{
		{"ERR_DEMO_01", []int{0}},
		{"如何处理 err_demo_01 故障", []int{0}},
		{"ERR_DEMO_01 ERR_DEMO_02", []int{0, 3}},
		{"ERR_01", []int{4}},
		{"ERR_01 ERR_02", []int{4, 6}},
	} {
		result := s.query(&retrieve.SearchKnowledgeRequest{Query: probe.query})
		missing := map[string]bool{}
		for _, i := range probe.want {
			missing[ids[i]] = true
		}
		for _, h := range result.RawHits {
			delete(missing, h.SourceId)
		}
		if len(missing) > 0 || len(result.RawHits) != len(probe.want) || !strings.Contains(result.RetrievalMode, mode) {
			s.Fatalf("%s expected %v via %s, got %+v", probe.query, probe.want, mode, result)
		}
	}
}
