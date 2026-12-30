package integration

import (
	"testing"

	"example.com/wiki/app/internal/biz"
	"example.com/wiki/app/internal/document"
)

func TestDocumentIsolationAndReplay(test *testing.T) {
	ctx := test.Context()
	store := newTestData(test)
	if err := store.exec(ctx, "INSERT INTO spaces(id,slug,created_at,updated_at) VALUES('a','a','',''),('b','b','','')"); err != nil {
		test.Fatal(err)
	}
	doc := biz.LibraryItem{ID: "doc", Title: "doc", Kind: "doc"}
	if err := store.SaveItem(ctx, "a", doc, false, document.New().Append("初稿")); err != nil {
		test.Fatal(err)
	}
	request := biz.Mutation{ID: doc.ID, Space: "b", Key: "edit", Payload: document.New().Append("补充"), Peer: biz.Presence{Client: "first"}}
	if _, err := store.Sync(ctx, request); err == nil {
		test.Fatal("cross-space access")
	}
	request.Space = "a"
	first, err := store.Sync(ctx, request)
	if err != nil || len(first.Updates) != 2 {
		test.Fatal(first, err)
	}
	request.After = first.Cursor
	request.Peer.Client = "second"
	second, err := store.Sync(ctx, request)
	if err != nil || len(second.Updates) != 0 || len(second.Peers) != 2 {
		test.Fatal(second, err)
	}
}
