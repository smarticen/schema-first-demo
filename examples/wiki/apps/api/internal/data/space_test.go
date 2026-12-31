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

func TestSpaceRepoCRUD(t *testing.T) {
	ctx := context.Background()
	data := newTestData(t)
	if data.dialect == "sqlite" {
		// Isolate single-table repository tests from parent table fixtures.
		_, _ = data.db.Exec("PRAGMA foreign_keys = OFF")
	}
	repo := NewSpaceRepo(data)

	input := &domain.Space{
		Slug:            "sample-slug-1",
		Name:            "sample-name-1",
		Description:     "sample-description-1",
		RefreshSchedule: "sample-refresh_schedule-1",
		Version:         10,
	}
	created, err := repo.CreateSpace(ctx, input)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Fatal("expected generated UUID")
	}
	if _, err := repo.CreateSpace(ctx, created); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("expected invalid argument for duplicate unique value, got %v", err)
	}

	got, err := repo.FindByID(ctx, created.ID)
	if err != nil || got.ID != created.ID {
		t.Fatalf("FindByID failed: %v", err)
	}

	list, err := repo.ListSpaces(ctx, aipquery.ListLimit(10))
	if err != nil || len(list) != 1 {
		t.Fatalf("List got %d items, err=%v", len(list), err)
	}

	updated, err := repo.UpdateSpace(ctx, &domain.Space{
		ID:              created.ID,
		Slug:            "sample-slug-2",
		Name:            "sample-name-2",
		Description:     "sample-description-2",
		RefreshSchedule: "sample-refresh_schedule-2",
		Version:         created.Version,
	})
	if err != nil || updated.ID != created.ID {
		t.Fatalf("Update failed: %v", err)
	}
	if _, err := repo.UpdateSpace(ctx, &domain.Space{
		ID:              created.ID,
		Slug:            "sample-slug-2",
		Name:            "sample-name-2",
		Description:     "sample-description-2",
		RefreshSchedule: "sample-refresh_schedule-2",
		Version:         created.Version,
	}); !kratoserrors.IsConflict(err) {
		t.Fatalf("expected version conflict on stale update, got %v", err)
	}

	if err := repo.DeleteSpace(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.FindByID(ctx, created.ID); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	_ = time.Second
}
