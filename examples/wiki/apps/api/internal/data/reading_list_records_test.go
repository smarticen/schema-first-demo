package data

import (
	"errors"
	"testing"

	"example.com/wiki/internal/domain"
	"github.com/google/uuid"
)

const owner = "owner@example.org"
const peer = "peer@example.org"

func memberFixture(t *testing.T) (*Data, domain.MemberScope) {
	t.Helper()
	d := newTestData(t)
	for _, space := range []string{"one", "two"} {
		if _, err := d.db.Exec("INSERT INTO spaces (id,slug,created_at,updated_at) VALUES (?,?,?,?)", space, space, "now", "now"); err != nil {
			t.Fatal(err)
		}
		for _, email := range []string{owner, peer} {
			if _, err := d.db.Exec("INSERT INTO members (space_id,email,role) VALUES (?,?,?)", space, email, "viewer"); err != nil {
				t.Fatal(err)
			}
		}
	}
	return d, domain.MemberScope{SpaceID: "one", OwnerEmail: owner, Version: 1}
}

func otherScopes() []domain.MemberScope {
	return []domain.MemberScope{
		{SpaceID: "one", OwnerEmail: peer, Version: 1},
		{SpaceID: "two", OwnerEmail: owner, Version: 1},
	}
}

func TestReadingListRecords(t *testing.T) {
	ctx := t.Context()
	d, scope := memberFixture(t)
	lists := NewReaderLists(d)
	first := lists(scope)
	input := func(id uuid.UUID, title string) *domain.ReadingList {
		return &domain.ReadingList{ID: id, Title: title}
	}
	saved, err := first.CreateReadingList(ctx, input(uuid.Nil, "weekend"))
	if err != nil {
		t.Fatal(err)
	}
	id := saved.ID
	if id == uuid.Nil || saved.SpaceID != "one" || saved.Title != "weekend" || saved.Version != 1 {
		t.Fatal(saved)
	}
	if _, err = first.CreateReadingList(ctx, input(uuid.Nil, "weekend")); !errors.Is(err, domain.ErrReadingListDuplicate) {
		t.Fatalf("duplicate title: %v", err)
	}
	for _, other := range otherScopes() {
		actor := lists(other)
		if _, err = actor.CreateReadingList(ctx, input(uuid.Nil, "weekend")); err != nil {
			t.Fatalf("title leaked across members or spaces: %v", err)
		}
		if item, err := actor.FindByID(ctx, id); item != nil || !errors.Is(err, domain.ErrReadingListNotFound) {
			t.Fatalf("foreign record %v: %v", item, err)
		}
		if _, err = actor.UpdateReadingList(ctx, input(id, "other")); !errors.Is(err, domain.ErrReadingListConflict) {
			t.Fatalf("unscoped update: %v", err)
		}
		if err = actor.DeleteReadingList(ctx, id); !errors.Is(err, domain.ErrReadingListConflict) {
			t.Fatalf("unscoped delete: %v", err)
		}
	}
	items, err := first.ListReadingLists(ctx)
	if err != nil || len(items) != 1 || items[0].ID != id || items[0].SpaceID != saved.SpaceID || items[0].Title != saved.Title || items[0].Version != 1 {
		t.Fatalf("scoped list: %v, %v", items, err)
	}
	write := input(id, "notes")
	updated, err := first.UpdateReadingList(ctx, write)
	if err != nil || updated.ID != id || updated.SpaceID != "one" || updated.Title != "notes" || updated.Version != 2 {
		t.Fatalf("update: %v, %v", updated, err)
	}
	if _, err = first.UpdateReadingList(ctx, write); !errors.Is(err, domain.ErrReadingListConflict) {
		t.Fatalf("stale update: %v", err)
	}
	if err = first.DeleteReadingList(ctx, id); !errors.Is(err, domain.ErrReadingListConflict) {
		t.Fatalf("stale delete: %v", err)
	}
	scope.Version = 2
	if err = lists(scope).DeleteReadingList(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err = first.FindByID(ctx, id); !errors.Is(err, domain.ErrReadingListNotFound) {
		t.Fatalf("record after delete: %v", err)
	}
}
