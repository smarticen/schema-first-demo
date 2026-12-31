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

func TestMetaSchemaRepoCRUD(t *testing.T) {
	ctx := context.Background()
	data := newTestData(t)
	if data.dialect == "sqlite" {
		// Isolate single-table repository tests from parent table fixtures.
		_, _ = data.db.Exec("PRAGMA foreign_keys = OFF")
	}
	repo := NewMetaSchemaRepo(data)

	input := &domain.MetaSchema{
		SpaceId:        "sample-space_id-1",
		SchemaKey:      "sample-schema_key-1",
		Title:          "sample-title-1",
		Version:        10,
		Properties:     json.RawMessage("[]"),
		Blocks:         json.RawMessage("[]"),
		Kind:           "sample-kind-1",
		InstancePolicy: "sample-instance_policy-1",
		InstanceList:   "sample-instance_list-1",
		Hint:           "sample-hint-1",
		Backfill:       false,
		Questions:      json.RawMessage("[]"),
		OrderedSets:    json.RawMessage("[]"),
		CoverageReview: "sample-coverage_review-1",
	}
	created, err := repo.CreateMetaSchema(ctx, input)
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

	list, err := repo.ListMetaSchemas(ctx, aipquery.ListLimit(10))
	if err != nil || len(list) != 1 {
		t.Fatalf("List got %d items, err=%v", len(list), err)
	}
	otherScope, err := repo.ListMetaSchemas(ctx, aipquery.ListLimit(10), aipquery.ListScope("space_id", "non-existent-scope"))
	if err != nil || len(otherScope) != 0 {
		t.Fatalf("Scoped list got %d items, err=%v", len(otherScope), err)
	}

	updated, err := repo.UpdateMetaSchema(ctx, &domain.MetaSchema{
		ID:             created.ID,
		SpaceId:        "sample-space_id-2",
		SchemaKey:      "sample-schema_key-2",
		Title:          "sample-title-2",
		Version:        created.Version,
		Properties:     json.RawMessage("[]"),
		Blocks:         json.RawMessage("[]"),
		Kind:           "sample-kind-2",
		InstancePolicy: "sample-instance_policy-2",
		InstanceList:   "sample-instance_list-2",
		Hint:           "sample-hint-2",
		Backfill:       true,
		Questions:      json.RawMessage("[]"),
		OrderedSets:    json.RawMessage("[]"),
		CoverageReview: "sample-coverage_review-2",
	})
	if err != nil || updated.ID != created.ID {
		t.Fatalf("Update failed: %v", err)
	}
	if _, err := repo.UpdateMetaSchema(ctx, &domain.MetaSchema{
		ID:             created.ID,
		SpaceId:        "sample-space_id-2",
		SchemaKey:      "sample-schema_key-2",
		Title:          "sample-title-2",
		Version:        created.Version,
		Properties:     json.RawMessage("[]"),
		Blocks:         json.RawMessage("[]"),
		Kind:           "sample-kind-2",
		InstancePolicy: "sample-instance_policy-2",
		InstanceList:   "sample-instance_list-2",
		Hint:           "sample-hint-2",
		Backfill:       true,
		Questions:      json.RawMessage("[]"),
		OrderedSets:    json.RawMessage("[]"),
		CoverageReview: "sample-coverage_review-2",
	}); !kratoserrors.IsConflict(err) {
		t.Fatalf("expected version conflict on stale update, got %v", err)
	}

	if err := repo.DeleteMetaSchema(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.FindByID(ctx, created.ID); !kratoserrors.IsNotFound(err) {
		t.Fatalf("expected not found after delete, got %v", err)
	}
	_ = time.Second
}
