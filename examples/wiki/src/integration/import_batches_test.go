package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
)

func (s scenario) remainingRoutes() map[string]struct{ Page, Schema string } {
	s.Helper()
	var raw string
	checkCall(s.T, s.db.QueryRowContext(s.Context(), "SELECT payload FROM published_evidence WHERE space_id=?", s.space).Scan(&raw))
	var v struct {
		Deferred map[string]struct{ Page, Schema string }
	}
	checkCall(s.T, json.Unmarshal([]byte(raw), &v))
	return v.Deferred
}

func TestBootstrapSplitSourceAndMissingDependency(t *testing.T) {
	s := example(t)
	rec := s.schema(&gen.MetaSchema{Title: "记录", SchemaKey: "events", Kind: "record"})
	raw := s.source("纪要", "独立的原件\n\n等待 [[wiki:events/event-c.md|条件]]", nil, nil)
	revision := s.saveAndSync(raw)
	_, err := s.work.ClassifyDocument(t.Context(), &source.ClassifyDocumentRequest{
		SpaceId: s.space, SourceId: raw.ID.String(), BaseVersion: revision, Targets: []*source.Classification{
			{Key: "first", EventId: "a", Topic: "上半场", SchemaId: rec.ID.String(), Anchors: []string{"p1"}},
			{Key: "next", EventId: "b", Topic: "下半场", SchemaId: rec.ID.String(), Anchors: []string{"p2"}},
		},
	})
	checkCall(t, err)
	s.source("关联说明", "需要 [[wiki:events/event-b.md|下半场]]", rec, map[string]string{"event_id": "d"})
	run := s.refresh("partial")
	pending := s.remainingRoutes()
	if run.Changed != 1 || run.Failed != 2 || len(pending) != 2 || pending[raw.ID.String()+"#next"].Page != "events/event-b.md" {
		t.Fatal(run, pending)
	}
	a := s.read("events/event-a.md")
	if len(s.pages()) != 1 || a.MarkdownBody != "独立的原件" {
		t.Fatal(a)
	}
	n := s.generation()
	s.refresh("failed")
	if s.generation() != n || len(s.remainingRoutes()) != 2 {
		t.Fatal("an empty retry changed the checkpoint")
	}
	s.source("就绪条件", "补充条件", rec, map[string]string{"event_id": "c"})
	s.refresh("succeeded")
	if len(s.remainingRoutes()) != 0 || len(s.pages()) != 4 || s.read(a.PageKey).Id != a.Id {
		t.Fatal("resuming did not preserve the first page or settle all routes")
	}
	if b := s.read("events/event-b.md"); !strings.Contains(b.MarkdownBody, "wiki:events/event-c.md") {
		t.Fatal(b)
	}
}

func TestBootstrapKeepsLastCommitOnLaterAuditFailure(t *testing.T) {
	s := example(t)
	rec := s.schema(&gen.MetaSchema{Title: "事件", SchemaKey: "events", Kind: "record"})
	for group := range 3 {
		var texts []string
		var targets []*source.Classification
		for i := range 44 {
			id := fmt.Sprintf("r%03d", 44*group+i)
			texts = append(texts, "原始记录 "+id)
			targets = append(targets, &source.Classification{Key: id, Topic: id, SchemaId: rec.ID.String(), EventId: id, Anchors: []string{fmt.Sprintf("p%d", i+1)}})
		}
		raw := s.source(fmt.Sprintf("纪要%d", group), strings.Join(texts, "\n\n"), nil, nil)
		rev := s.saveAndSync(raw)
		_, err := s.work.ClassifyDocument(t.Context(), &source.ClassifyDocumentRequest{
			SpaceId: s.space, SourceId: raw.ID.String(), BaseVersion: rev, Targets: targets,
		})
		checkCall(t, err)
	}
	checkCall(t, s.exec(t.Context(), `CREATE TRIGGER reject_second BEFORE INSERT ON audit_log
        WHEN NEW.action='publish' AND EXISTS(SELECT 1 FROM audit_log WHERE space_id=NEW.space_id AND action='publish')
        BEGIN SELECT RAISE(ABORT,'second audit offline'); END`))
	initial := s.generation()
	run := s.refresh("partial")
	if run.Publications != 1 || run.Changed != 128 || !strings.Contains(run.Reason, "second audit offline") || s.generation() != initial+1 || len(s.remainingRoutes()) != 4 {
		t.Fatal(run, s.generation(), s.remainingRoutes())
	}
	history := s.runHistory()
	if len(history) != 1 || history[0].PublicationCount != 1 || history[0].ChangedCount != 128 || history[0].Unchanged {
		t.Fatal("partial checkpoint did not persist", history)
	}
	var count int
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM publication_routes").Scan(&count))
	if count != 128 {
		t.Fatal("a failed route leaked into the checkpoint", count)
	}
	first := s.read("events/event-r000.md")
	checkCall(t, s.exec(t.Context(), "DROP TRIGGER reject_second"))
	// The saved manifest, not the previous worker, is sufficient for resumption.
	next := s.refresh("succeeded")
	if next.Changed != 4 || s.generation() != initial+2 || len(s.remainingRoutes()) != 0 || s.read(first.PageKey).Id != first.Id {
		t.Fatal(next, s.generation())
	}
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM publication_routes").Scan(&count))
	if count != 132 {
		t.Fatal(count)
	}
	s.refresh("succeeded")
	if s.generation() != initial+2 {
		t.Fatal("completed import was retried")
	}
}

func TestBootstrapMigrationCannotCommitAValidSubset(t *testing.T) {
	s := example(t)
	kind := s.schema(&gen.MetaSchema{Title: "手册", SchemaKey: "manual", Properties: json.RawMessage(`[{"key":"team","value_type":"text"}]`)})
	s.source("第一份", "第一份材料", kind, map[string]string{"team": "乙"})
	s.source("第二份", "第二份材料", kind, nil)
	s.refresh("succeeded")
	old := s.generation()
	kind.Properties = json.RawMessage(`[{"key":"team","value_type":"text","required":true}]`)
	kind = s.schema(kind)
	s.source("后来", "新材料", kind, map[string]string{"team": "甲"})
	s.refresh("failed")
	if len(s.pages()) != 2 || s.generation() != old || len(s.remainingRoutes()) != 0 {
		t.Fatal("a migration was treated as bootstrap")
	}
}
