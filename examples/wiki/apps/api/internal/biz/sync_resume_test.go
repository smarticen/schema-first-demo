package biz

import (
	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	"example.com/wiki/internal/connector"
	"testing"
)

func TestResumeRequiresRevalidatedBytes(t *testing.T) {
	const key = "attachment:5"
	const contents = "verified raw content"
	newRun := func() *importRun {
		return &importRun{
			id: "root", root: &domain.Source{SourceType: "confluence"},
			docs:      map[string]*source.ConnectorItem{key: {ExternalId: key, Version: "same", Container: "page:1"}},
			known:     map[string]string{key: "same", "page:1": "parent-revision"},
			originals: map[string]string{key: digest(contents)},
			problems:  map[string]bool{},
		}
	}
	pending := obligation{SourceID: "root", DocumentID: key, Revision: "same", Attempt: "previous"}
	item := connector.Item{Key: key, Kind: "attachment", Container: "page:1", Body: []byte(contents), Filename: "表格.xlsx", Revision: "same"}
	r := newRun()
	r.restoreTasks([]obligation{pending, pending})
	if r.known[key] != "" || r.known["page:1"] != "" || !r.reuse(item) {
		t.Fatal("resume must fetch again before reusing the saved projection")
	}
	for name, edit := range map[string]func(*connector.Item){
		"no bytes":                     func(v *connector.Item) { v.Body = nil },
		"same revision different body": func(v *connector.Item) { v.Body = []byte("changed"); v.Unchanged = true },
		"new revision":                 func(v *connector.Item) { v.Revision = "new" },
		"new parent":                   func(v *connector.Item) { v.Container = "page:3" },
		"linked resources":             func(v *connector.Item) { v.Filename = "doc.html" },
	} {
		next := item
		edit(&next)
		if r.reuse(next) {
			t.Errorf("unsafe reuse for %s", name)
		}
	}
	for _, other := range []obligation{
		{SourceID: "root", DocumentID: key, Attempt: "access:other"},
		{SourceID: "root", DocumentID: key, Revision: "different", Attempt: "other"},
	} {
		r = newRun()
		r.restoreTasks([]obligation{other, pending})
		if r.reuse(item) {
			t.Fatal("unresolved conflicting observation was ignored")
		}
	}
	for _, mutate := range []func(*importRun){
		func(run *importRun) { run.known[key] = "" }, // Explicit full request or parser generation change.
		func(run *importRun) { run.problems[key] = true },
		func(run *importRun) { delete(run.originals, key) },
	} {
		r = newRun()
		mutate(r)
		r.restoreTasks([]obligation{pending})
		if r.reuse(item) {
			t.Fatal("unverified local projection was reused")
		}
	}
}
