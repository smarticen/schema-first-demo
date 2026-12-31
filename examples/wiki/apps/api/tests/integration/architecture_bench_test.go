package integration

import (
	"fmt"
	"testing"

	"example.com/wiki/internal/domain"
)

// Measure the whole local path with a real transaction and committed audit.
// Each iteration edits the same source so a cached result cannot satisfy it.
func BenchmarkPublishRevision(b *testing.B) {
	b.Setenv("WIKI_EMBED_URL", "")
	b.Setenv("WIKI_EMBED_MODEL", "")
	app := newPublisher(b)
	ctx := b.Context()
	space, err := app.deps.Space.CreateSpace(ctx, &domain.Space{Name: "Docs", Slug: "docs"})
	if err != nil {
		b.Fatal(err)
	}
	id := space.ID.String()
	src, err := app.deps.Source.CreateSource(ctx, &domain.Source{SpaceId: id, Name: "Sample", Config: map[string]string{"content": "Initial"}})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var revisions int
	for b.Loop() {
		revisions++
		current, err := app.deps.Source.GetSource(ctx, src.ID)
		if err != nil {
			b.Fatal(err)
		}
		current.Config["content"] = fmt.Sprintf("Revision %d", revisions)
		if _, err := app.deps.Source.UpdateSource(ctx, current); err != nil {
			b.Fatal(err)
		}
		run, err := app.work.Refresh(ctx, id, false, nil)
		if err != nil || run.Changed != 1 {
			b.Fatal(run, err)
		}
	}
	var audits int
	err = app.db.QueryRowContext(ctx, "SELECT count(*) FROM audit_log WHERE space_id=? AND action='publish'", id).Scan(&audits)
	if err != nil || audits != revisions {
		b.Fatalf("audits %d for %d revisions: %v", audits, revisions, err)
	}
}
