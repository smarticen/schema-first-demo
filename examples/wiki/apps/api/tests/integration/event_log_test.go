package integration

import (
	"strings"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func TestEventLogCitations(t *testing.T) {
	s := example(t)
	ctx := t.Context()
	const record = `{"code":"OBS_8721","message":"同步超时"}`
	req := &wiki.UploadDocumentRequest{
		SpaceId: s.space, Filename: "同步记录.jsonl",
		Content: []byte("{}\r\n\r\n" + record + "\n"),
	}
	doc, err := s.work.UploadDocument(ctx, req)
	checkCall(t, err)
	req.ReplaceId, req.BaseVersion = doc.Id, doc.Version
	req.Content = []byte("{}\nmalformed")
	if _, err := s.work.UploadDocument(ctx, req); err == nil || !strings.Contains(err.Error(), "第 2 行") {
		t.Fatalf("malformed replacement: %v", err)
	}
	query := &retrieve.SearchKnowledgeRequest{Query: "OBS_8721", SourceId: doc.Id}
	hits := s.query(query).RawHits
	if len(hits) != 1 || hits[0].Version != doc.Version || hits[0].Locator != "line=3" {
		t.Fatalf("expected original record after failed replacement: %v", hits)
	}
	req.Content = []byte(`{"code":"OBS_9000"}`)
	latest, err := s.work.UploadDocument(ctx, req)
	checkCall(t, err)
	if hits := s.query(query).RawHits; len(hits) != 0 {
		t.Fatalf("stale record in latest search: %v", hits)
	}
	got, err := s.work.ReadRawSource(ctx, &retrieve.ReadRawSourceRequest{
		SpaceId: s.space, SourceId: doc.Id, Version: hits[0].Version, Anchor: hits[0].Locator,
	})
	checkCall(t, err)
	if got.Content != record || got.Locator != "line=3" || got.Version != doc.Version || got.LatestVersion != latest.Version {
		t.Fatalf("citation moved after replacement: %v", got)
	}
}
