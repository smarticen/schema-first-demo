package integration

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/biz"
)

// The provider is an HTTP fixture. The importer, publication, raw objects,
// grants and search all run against the real isolated Wiki database.
type kmsTree struct {
	deniedPath              string
	code                    int
	animation               []byte
	denyAt, visits, version atomic.Int32
}

func kmsPage(id, version int, body string) string {
	return fmt.Sprintf(`{"id":"%d","title":"手册%d","version":{"number":%d},"body":{"view":{"value":"<p>%s</p>"}}}`, id, id, version, body)
}

func (m *kmsTree) serve(w http.ResponseWriter, req *http.Request) {
	path := strings.TrimPrefix(req.URL.Path, "/wiki/rest/api/content/")
	if path == m.deniedPath && m.denyAt.Load() > 0 && m.visits.Add(1) == m.denyAt.Load() {
		w.WriteHeader(m.code)
		return
	}
	switch path {
	case "1":
		fmt.Fprint(w, kmsPage(1, 1, "ROOT_101"))
	case "1/child/page":
		version := int(m.version.Load())
		fmt.Fprintf(w, `{"results":[%s,%s]}`, kmsPage(2, 1, "BRANCH_202"), kmsPage(3, version, fmt.Sprintf("SIBLING_%d", version)))
	case "2/child/page":
		fmt.Fprintf(w, `{"results":[%s]}`, kmsPage(4, 1, "CHILD_404<img src='/wiki/media.gif'>"))
	case "4/child/attachment":
		fmt.Fprint(w, `{"results":[{"id":"5","title":"附件.txt","version":{"number":1},"_links":{"download":"/wiki/file.txt"}}]}`)
	case "/wiki/file.txt":
		fmt.Fprint(w, "ATTACH_505")
	case "/wiki/media.gif":
		_, _ = w.Write(m.animation)
	default:
		fmt.Fprint(w, `{"results":[]}`)
	}
}

func TestKMSDeniedBranchKeepsVerifiedSiblings(t *testing.T) {
	for _, test := range []struct {
		path  string
		code  int
		visit int32
	}{
		{"2/child/page", http.StatusForbidden, 1},
		{"2/child/attachment", http.StatusNotFound, 2},
	} {
		t.Run(test.path, func(t *testing.T) {
			_, data := testAnimation(t)
			tree := &kmsTree{deniedPath: test.path, code: test.code, animation: data}
			checkKMSBranch(t, tree, test.visit)
		})
	}
}

func checkKMSBranch(t *testing.T, tree *kmsTree, visit int32) {
	s := example(t)
	ctx := t.Context()
	_, _, topic := s.textQuestion()
	q := switchRequest(topic, "R2")
	tree.version.Store(1)
	remote := tenant(t, tree.serve)
	root := s.connect("confluence", remote.URL+"/wiki", "page:1")
	s.pullCount(root, 5)
	originals := s.remote(root)
	read := func(key string) biz.Snapshot {
		t.Helper()
		if originals[key] == nil {
			t.Fatal("missing original", key)
		}
		snap, err := s.work.Read(ctx, s.space, originals[key].SourceId, "")
		checkCall(t, err)
		return snap
	}
	branch, child, attachment := read("page:2"), read("page:4"), read("attachment:5")
	copy := fixtureCopy(s, child, "COPY_606")
	s.refresh("succeeded")
	assertBranchProjection(s, true)
	s.decision(q, "certain", "开")
	grant := &retrieve.ShareMediaRequest{SpaceId: s.space, AssetId: child.ID, Version: child.Cursor, Enabled: true}
	if _, err := s.work.ShareMedia(ctx, grant); err != nil {
		t.Fatal(err)
	}

	tree.version.Store(2)
	tree.denyAt.Store(visit)
	if _, _, err := s.work.Sync(ctx, root.ID.String(), false); err == nil {
		t.Fatal("incomplete branch advanced the provider cursor")
	}
	s.decision(q, "pending", "")
	assertBranchProjection(s, false)
	assertCurrentMirror(s, read("page:1"), "ROOT_101", true)
	assertCurrentMirror(s, read("page:3"), "SIBLING_2", true)
	for _, doc := range []biz.Snapshot{branch, child, attachment, copy} {
		assertCurrentMirror(s, doc, strings.Fields(doc.Content)[0], false)
		if _, err := s.work.Read(ctx, s.space, doc.ID, doc.Cursor); err == nil {
			t.Fatal("historical read bypassed the denied collection", doc.Name)
		}
	}
	if _, err := s.work.ShareMedia(ctx, grant); err == nil {
		t.Fatal("could grant suspended historical media")
	}
	tree.denyAt.Store(0)
	s.pullCount(root, 0)
	assertCurrentMirror(s, branch, "BRANCH_202", true)
	assertCurrentMirror(s, child, "CHILD_404", true)
	assertCurrentMirror(s, attachment, "ATTACH_505", true)
	assertCurrentMirror(s, copy, "COPY_606", true)
	s.decision(q, "certain", "开")
	var count int
	checkCall(t, s.db.QueryRowContext(ctx, "SELECT count(*) FROM media_grants WHERE space_id=? AND source_id=?", s.space, child.ID).Scan(&count))
	if count != 0 {
		t.Fatal("recovery revived previously granted media")
	}
	s.refresh("succeeded")
	assertBranchProjection(s, true)
}

func assertBranchProjection(s scenario, visible bool) {
	s.Helper()
	pages, err := s.work.BrowseDirectory(s.Context(), &wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "*", Limit: 100})
	checkCall(s.T, err)
	var cards, bodies strings.Builder
	for _, row := range pages.Items {
		cards.WriteString(row.Summary)
		bodies.WriteString(s.read(row.PageKey).MarkdownBody)
		if !visible && (row.Title == "手册2" || row.Title == "手册4" || row.Title == "附件.txt" || row.Title == "COPY_606") {
			s.Fatalf("suspended page title still in directory: %q", row.Title)
		}
	}
	for _, code := range []string{"BRANCH_202", "CHILD_404", "ATTACH_505", "COPY_606"} {
		listed, readable := strings.Contains(cards.String(), code), strings.Contains(bodies.String(), code)
		if listed != visible || readable != visible {
			s.Fatalf("branch %s listed=%v readable=%v want visible=%v", code, listed, readable, visible)
		}
	}
}

func TestLarkNodeAccessAndInterruptedPagination(t *testing.T) {
	s := example(t)
	var failure atomic.Int32
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/wiki/v2/spaces/111/nodes" {
			fmt.Fprintf(w, `{"code":0,"data":{"content":%q}}`, strings.Split(r.URL.Path, "/")[5]+"_601")
			return
		}
		switch {
		case r.URL.Query().Get("parent_node_token") == "":
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"node_token":"branch","obj_token":"branch","obj_type":"doc","obj_edit_time":"1","has_child":true},{"node_token":"sibling","obj_token":"sibling","obj_type":"doc","obj_edit_time":"1"}]}}`)
		case r.URL.Query().Get("page_token") == "":
			fmt.Fprint(w, `{"code":0,"data":{"has_more":true,"page_token":"next","items":[{"node_token":"child","obj_token":"child","obj_type":"doc","obj_edit_time":"1"}]}}`)
		case failure.Load() != 0:
			w.WriteHeader(int(failure.Load()))
		default:
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"node_token":"tail","obj_token":"tail","obj_type":"doc","obj_edit_time":"1"}]}}`)
		}
	})
	root := s.connect("feishu", remote.URL, "111")
	s.pullCount(root, 4)
	originals := s.remote(root)
	check := func(key string, visible bool) {
		t.Helper()
		assertCurrentMirror(s, biz.Snapshot{ID: originals[key].SourceId}, key+"_601", visible)
	}
	for _, status := range []int32{http.StatusServiceUnavailable, http.StatusForbidden} {
		failure.Store(status)
		if _, _, err := s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
			t.Fatal("interrupted traversal succeeded")
		}
		check("sibling", true)
		for _, key := range []string{"branch", "child", "tail"} {
			check(key, status == http.StatusServiceUnavailable)
		}
	}
	failure.Store(0)
	s.pullCount(root, 0)
	for key := range originals {
		check(key, true)
	}
}
