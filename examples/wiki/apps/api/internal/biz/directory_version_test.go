package biz

import "testing"

func TestDirectoryVersionEncoding(t *testing.T) {
	item := LibraryItem{ID: "id", Kind: "doc", Parent: "parent", Title: "title"}
	want := digest(`["id","doc","parent","title"]`)
	item.Author, item.Updated, item.Version, item.IsMine = "editor", "later", "revision", true
	if got := item.listing().Etag; got != want {
		t.Fatalf("incompatible directory tag %q, want %q", got, want)
	}
	item.ID = "recreated"
	if item.listing().Etag == want {
		t.Fatal("new item inherited the deleted item's tag")
	}
}
