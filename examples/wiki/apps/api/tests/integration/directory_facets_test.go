package integration

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestIndependentFacetWindowUsesExactLabels(t *testing.T) {
	s := example(t)
	typ := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "guides", Properties: json.RawMessage(`[{"key":"小组","value_type":"text","multiple":true}]`)})
	for i, labels := range [][]string{{"甲,乙", "[待核]"}, {"甲", "乙"}, {"甲,乙"}, {"[待核]"}, {"甲"}, {"稳定", "春季"}} {
		s.source(fmt.Sprintf("手册%d", i+1), "操作说明", typ, map[string]string{"@values": jsonString(map[string][]string{"小组": labels})})
	}
	s.refresh("succeeded")
	// Every title includes 手册. A nonempty title query deliberately uses
	// the detailed evaluator on precisely the same set of pages.
	walk := func(value, text string, expected int) []string {
		t.Helper()
		req := &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "guides", Limit: 1, Query: text, Filters: map[string]string{"小组": value}}
		var ids []string
		for {
			page, err := s.work.BrowseDirectory(t.Context(), req)
			checkCall(t, err)
			if int(page.Total) != expected || len(page.Items) > 1 || len(ids) > expected {
				t.Fatalf("label %#v: %+v", value, page)
			}
			for _, row := range page.Items {
				ids = append(ids, row.Id)
			}
			if page.NextCursor == "" {
				break
			}
			req.Cursor = page.NextCursor
		}
		if len(ids) != expected {
			t.Fatal("wrong number of pages", ids)
		}
		return ids
	}
	for value, n := range map[string]int{"甲": 2, "乙": 1, "甲,乙": 2, "[待核]": 2, "甲,乙,": 0, "稳定": 1, "春": 0} {
		a, b := walk(value, "", n), walk(value, "手册", n)
		if !slices.Equal(a, b) {
			t.Fatalf("inconsistent facet pages %q: %v vs %v", value, a, b)
		}
	}
	// Pending attributes have already stopped serving; a stale directory
	// projection cannot keep them in the counts.
	_, err := s.db.ExecContext(t.Context(), "UPDATE wiki_pages SET quality='pending' WHERE space_id=? AND title=?", s.space, "手册1")
	checkCall(t, err)
	walk("甲,乙", "", 1)
	walk("[待核]", "", 1)
}
