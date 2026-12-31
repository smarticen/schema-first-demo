package integration

import (
	"encoding/json"
	"testing"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func (s scenario) byTitle(title string) *domain.WikiPage {
	s.Helper()
	var found *domain.WikiPage
	for _, p := range s.pages() {
		if p.Title != title || p.Archived {
			continue
		}
		if found != nil {
			s.Fatal("duplicate active carrier", title)
		}
		found = p
	}
	if found == nil {
		s.Fatal("carrier omitted", title)
	}
	return found
}

func TestBackfillOnlyWithDirectMaterialOrExplicitRequest(t *testing.T) {
	s := example(t)
	old := s.source("旧手册", "历史正文", nil, nil)
	s.refresh("succeeded")
	before := s.byTitle(old.Name)
	if before.SchemaId != "" || before.TopicId == "" {
		t.Fatal(before)
	}
	kind := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "manual"})
	newDoc := s.source("新手册", "新到资料", nil, nil)
	s.source("无关消息", "与手册无关", nil, nil)
	s.refresh("succeeded")
	assert := func() {
		t.Helper()
		p := s.byTitle(old.Name)
		if p.TopicId != before.TopicId || p.SchemaId != "" || p.PageKey != before.PageKey {
			t.Fatal("unrelated event reclassified history", p)
		}
		if fresh := s.byTitle(newDoc.Name); fresh.SchemaId != kind.ID.String() {
			t.Fatal("fresh direct material lost", fresh)
		}
	}
	assert()
	kind.Questions = json.RawMessage(`[{"id":"available","label":"可用","primary_kind":"none"}]`)
	kind = s.schema(kind)
	s.source("第三条记录", "单独登记", nil, nil)
	s.refresh("succeeded")
	assert()
	kind.Backfill = true
	s.schema(kind)
	s.refresh("succeeded")
	after := s.byTitle(old.Name)
	if after.SchemaId != kind.ID.String() || after.TopicId == before.TopicId || after.TopicId == "" {
		t.Fatal("explicit backfill omitted or reassigned the untyped carrier", after)
	}
	// Adding a new typed topic is not a cross-type transfer. The raw
	// carrier's registry identity cannot be reassigned to the new type.
	var schema, key string
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT schema_id,page_key FROM topic_registry WHERE space_id=? AND topic_id=?", s.space, before.TopicId).Scan(&schema, &key))
	if schema != "" || key != before.PageKey {
		t.Fatal("untyped identity was reassigned", schema, key)
	}
	if _, err := s.work.ReadPublishedPage(t.Context(), &wiki.ReadPublishedPageRequest{SpaceId: s.space, PageKey: before.PageKey}); err == nil {
		t.Fatal("alias silently redirected to a different topic")
	}
	s.source("无需回溯", "另一次变更", nil, nil)
	s.refresh("succeeded")
	if later := s.byTitle(old.Name); later.TopicId != after.TopicId || later.Version != after.Version {
		t.Fatal("backfill action consumed twice", later)
	}
}

func TestDispositionAndPermanentTopicIdentity(t *testing.T) {
	s := example(t)
	kind := s.schema(&domain.MetaSchema{Title: "手册", SchemaKey: "manual"})
	other := s.schema(&domain.MetaSchema{Title: "说明", SchemaKey: "docs"})
	oldSource := s.source("打印", "原文", kind, map[string]string{"topic": "打印"})
	s.refresh("succeeded")
	old := s.read("manual/打印.md")
	for _, invalid := range []struct{ mode, target string }{{"", ""}, {"merge", ""}, {"archive", other.ID.String()}, {"delete", other.ID.String()}, {"merge", kind.ID.String()}} {
		if err := s.retire(kind, invalid.mode, invalid.target); err == nil {
			t.Fatalf("invalid disposition %+v accepted", invalid)
		}
		if len(s.inspect().Pending) != 0 {
			t.Fatal("failed request changed target")
		}
	}
	checkCall(t, s.retire(kind, "delete", ""))
	if err := s.retire(kind, "archive", ""); err == nil {
		t.Fatal("accepted a second disposition")
	}
	report := s.inspect()
	if len(report.Pending) != 1 || report.Pending[0].Strategy != "delete" {
		t.Fatal("second request changed saved target", report)
	}
	s.refresh("succeeded")
	checkCall(t, s.deleteSource(t.Context(), oldSource.ID))
	s.source("打印", "新材料", other, map[string]string{"topic": "打印"})
	s.refresh("succeeded")
	if current := s.byTitle("打印"); current.TopicId == old.TopicId || current.TopicId == "" {
		t.Fatal("reused retired topic", current)
	}
	var retired bool
	checkCall(t, s.db.QueryRowContext(t.Context(), "SELECT retired FROM topic_registry WHERE space_id=? AND topic_id=?", s.space, old.TopicId).Scan(&retired))
	if !retired {
		t.Fatal("retired registration lost")
	}
}
