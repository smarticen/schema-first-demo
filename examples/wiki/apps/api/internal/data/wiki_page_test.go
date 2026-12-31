package data

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

func TestWikiPageRepoCRUD(t *testing.T) {
	ctx := context.Background()
	data := newTestData(t)
	if data.dialect == "sqlite" {
		// Isolate single-table repository tests from parent table fixtures.
		_, _ = data.db.Exec("PRAGMA foreign_keys = OFF")
	}
	repo := NewWikiPageRepo(data)

	input := &domain.WikiPage{
		SpaceId:        "sample-space_id-1",
		PageKey:        "sample-page_key-1",
		Title:          "sample-title-1",
		Summary:        "sample-summary-1",
		MarkdownBody:   "sample-markdown_body-1",
		Version:        10,
		SourceRefs:     []string{"sample-source_refs-1"},
		SchemaId:       "sample-schema_id-1",
		Attributes:     map[string]string{"k": "v1"},
		Entries:        json.RawMessage("[]"),
		Archived:       false,
		IdentityKey:    "sample-identity_key-1",
		Quality:        "sample-quality-1",
		Comparisons:    map[string]string{"k": "v1"},
		AttributeFacts: json.RawMessage("[]"),
		TopicId:        "sample-topic_id-1",
	}
	created, err := repo.CreateWikiPage(ctx, input)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected generated UUID")
	}

	got, err := repo.FindByID(ctx, created.ID)
	if err != nil || got.ID != created.ID {
		t.Fatalf("FindByID failed: %v", err)
	}

	list, err := repo.ListWikiPages(ctx, aipquery.ListLimit(10))
	if err != nil || len(list) != 1 {
		t.Fatalf("List got %d items, err=%v", len(list), err)
	}
	otherScope, err := repo.ListWikiPages(ctx, aipquery.ListLimit(10), aipquery.ListScope("space_id", "non-existent-scope"))
	if err != nil || len(otherScope) != 0 {
		t.Fatalf("Scoped list got %d items, err=%v", len(otherScope), err)
	}

	updated, err := repo.UpdateWikiPage(ctx, &domain.WikiPage{
		ID:             created.ID,
		SpaceId:        "sample-space_id-2",
		PageKey:        "sample-page_key-2",
		Title:          "sample-title-2",
		Summary:        "sample-summary-2",
		MarkdownBody:   "sample-markdown_body-2",
		Version:        created.Version,
		SourceRefs:     []string{"sample-source_refs-2"},
		SchemaId:       "sample-schema_id-2",
		Attributes:     map[string]string{"k": "v2"},
		Entries:        json.RawMessage("[]"),
		Archived:       true,
		IdentityKey:    "sample-identity_key-2",
		Quality:        "sample-quality-2",
		Comparisons:    map[string]string{"k": "v2"},
		AttributeFacts: json.RawMessage("[]"),
		TopicId:        "sample-topic_id-2",
	})
	if err != nil || updated.ID != created.ID {
		t.Fatalf("Update failed: %v", err)
	}
	if _, err := repo.UpdateWikiPage(ctx, &domain.WikiPage{
		ID:             created.ID,
		SpaceId:        "sample-space_id-2",
		PageKey:        "sample-page_key-2",
		Title:          "sample-title-2",
		Summary:        "sample-summary-2",
		MarkdownBody:   "sample-markdown_body-2",
		Version:        created.Version,
		SourceRefs:     []string{"sample-source_refs-2"},
		SchemaId:       "sample-schema_id-2",
		Attributes:     map[string]string{"k": "v2"},
		Entries:        json.RawMessage("[]"),
		Archived:       true,
		IdentityKey:    "sample-identity_key-2",
		Quality:        "sample-quality-2",
		Comparisons:    map[string]string{"k": "v2"},
		AttributeFacts: json.RawMessage("[]"),
		TopicId:        "sample-topic_id-2",
	}); !kratoserrors.IsConflict(err) {
		t.Fatalf("expected version conflict on stale update, got %v", err)
	}

	if err := repo.DeleteWikiPage(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.FindByID(ctx, created.ID); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	_ = time.Second
}
