package biz

import "testing"

func TestLibraryParentChain(t *testing.T) {
	known := map[string]LibraryItem{
		"a": {ID: "a", Kind: "folder"},
		"b": {ID: "b", Kind: "folder", Parent: "a"},
	}
	newDoc := LibraryItem{ID: "c", Parent: "b"}
	if !validParentChain(newDoc, known) {
		t.Fatal("every existing folder may be part of a valid path")
	}
	if validParentChain(LibraryItem{ID: "a", Parent: "b"}, known) {
		t.Fatal("a folder cannot move below itself")
	}
	for _, parent := range []LibraryItem{
		{ID: "a", Kind: "folder", Parent: "b"},
		{ID: "a", Kind: "folder", Parent: "outside"},
		{ID: "a", Kind: "doc"},
	} {
		known["a"] = parent
		if validParentChain(newDoc, known) {
			t.Fatalf("accepted broken parent chain through %+v", parent)
		}
		if !validParentChain(LibraryItem{ID: "b"}, known) {
			t.Fatal("moving a folder back to the root should repair a broken path")
		}
	}
}
