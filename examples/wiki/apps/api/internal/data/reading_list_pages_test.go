package data

import (
	"errors"
	"testing"

	"example.com/wiki/internal/domain"
)

// Check the SQL boundary even when a caller bypasses the service layer.
func TestReadingListPages(t *testing.T) {
	ctx := t.Context()
	d, scope := memberFixture(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := d.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"moon", "cloud"} {
		exec("INSERT INTO wiki_pages(id,space_id,page_key,title,created_at,updated_at) VALUES(?,?,?,?,?,?)",
			id, scope.SpaceID, "sky/"+id, id, "now", "now")
	}
	lists := NewReaderLists(d)
	reader := lists(scope)
	list, err := reader.CreateReadingList(ctx, &domain.ReadingList{Title: "Weekend"})
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.ChangePage(ctx, list.ID, "moon", domain.AddReadingPage); err != nil {
		t.Fatal(err)
	}
	for _, other := range otherScopes() {
		for _, op := range []struct {
			page   string
			action domain.ReadingPageAction
		}{
			{"cloud", domain.AddReadingPage},
			{"moon", domain.MarkReadingPageRead},
			{"moon", domain.RemoveReadingPage},
		} {
			err := lists(other).ChangePage(ctx, list.ID, op.page, op.action)
			if !errors.Is(err, domain.ErrReadingListPageUnavailable) {
				t.Fatalf("foreign write %v: %v", op, err)
			}
		}
	}
	check := func(title string) {
		t.Helper()
		got, err := reader.FindByID(ctx, list.ID)
		if err != nil {
			t.Fatal(err)
		}
		if title == "" && len(got.Pages) == 0 {
			return
		}
		want := domain.ReadingListPage{PageID: "moon", PageKey: "sky/moon", Title: title}
		if title == "" || len(got.Pages) != 1 || got.Pages[0] != want {
			t.Fatalf("expected visible title %q, got %+v", title, got.Pages)
		}
	}
	check("moon")
	exec("UPDATE wiki_pages SET archived=1 WHERE id='moon'")
	check("")
	exec("UPDATE wiki_pages SET archived=0,title='latest' WHERE id='moon'")
	check("latest")
	exec("DELETE FROM wiki_pages WHERE id='moon'")
	check("")

	exec("DELETE FROM members WHERE space_id=? AND email=?", scope.SpaceID, scope.OwnerEmail)
	exec("INSERT INTO members (space_id,email,role) VALUES (?,?,'viewer')", scope.SpaceID, scope.OwnerEmail)
	if got, err := reader.FindByID(ctx, list.ID); got != nil || !errors.Is(err, domain.ErrReadingListNotFound) {
		t.Fatalf("old reading list after rejoin: %v, %v", got, err)
	}
}
