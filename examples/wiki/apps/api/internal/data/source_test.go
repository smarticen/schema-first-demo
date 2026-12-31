package data

import (
	"context"
	"testing"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

func TestSourceRepoCRUD(t *testing.T) {
	ctx := context.Background()
	data := newTestData(t)
	if data.dialect == "sqlite" {
		// Isolate single-table repository tests from parent table fixtures.
		_, _ = data.db.Exec("PRAGMA foreign_keys = OFF")
	}
	repo := NewSourceRepo(data)

	input := &domain.Source{
		SpaceId:    "sample-space_id-1",
		Name:       "sample-name-1",
		SourceType: "sample-source_type-1",
		Tags:       []string{"sample-tags-1"},
		Config:     map[string]string{"k": "v1"},
		SyncCursor: "sample-sync_cursor-1",
	}
	created, err := repo.CreateSource(ctx, input)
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

	list, err := repo.ListSources(ctx, aipquery.ListLimit(10))
	if err != nil || len(list) != 1 {
		t.Fatalf("List got %d items, err=%v", len(list), err)
	}
	otherScope, err := repo.ListSources(ctx, aipquery.ListLimit(10), aipquery.ListScope("space_id", "non-existent-scope"))
	if err != nil || len(otherScope) != 0 {
		t.Fatalf("Scoped list got %d items, err=%v", len(otherScope), err)
	}

	updated, err := repo.UpdateSource(ctx, &domain.Source{
		ID:         created.ID,
		SpaceId:    "sample-space_id-2",
		Name:       "sample-name-2",
		SourceType: "sample-source_type-2",
		Tags:       []string{"sample-tags-2"},
		Config:     map[string]string{"k": "v2"},
		SyncCursor: "sample-sync_cursor-2",
	})
	if err != nil || updated.ID != created.ID {
		t.Fatalf("Update failed: %v", err)
	}

	if err := repo.DeleteSource(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.FindByID(ctx, created.ID); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	_ = time.Second
}
