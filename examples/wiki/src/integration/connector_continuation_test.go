package integration

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/wiki/app/internal/biz"
)

// These HTTP fixtures exercise both the initial enumeration and the
// second, independent confirmation walk. A missing token is never a
// reason to revoke a prefix already read by the current principal.
func TestConnectorPageDenialDoesNotRevokeVerifiedPrefix(t *testing.T) {
	for _, kind := range []string{"confluence", "feishu"} {
		t.Run(kind, func(t *testing.T) { checkInventoryContinuation(t, kind) })
	}
}

type continuationHTTP struct {
	status, denyAt, visits atomic.Int32
}

func (c *continuationHTTP) serve(w http.ResponseWriter, r *http.Request) {
	kms := strings.HasPrefix(r.URL.Path, "/wiki/")
	if kms && strings.Contains(r.URL.Path, "/child/attachment") {
		fmt.Fprint(w, `{"results":[]}`)
		return
	}
	if !kms && strings.HasSuffix(r.URL.Path, "/raw_content") {
		id := strings.Split(r.URL.Path, "/")[5]
		fmt.Fprintf(w, `{"code":0,"data":{"content":"PAGE_10%s"}}`, id)
		return
	}
	first := r.URL.Query().Get("start") == "0"
	if !kms {
		first = r.URL.Query().Get("page_token") == ""
	}
	if !first && c.status.Load() != 0 && c.visits.Add(1) == c.denyAt.Load() {
		w.WriteHeader(int(c.status.Load()))
		return
	}
	if kms {
		if first {
			fmt.Fprintf(w, `{"start":0,"results":[%s],"_links":{"next":"?start=1"}}`, kmsPage(1, 1, "PAGE_101"))
		} else {
			fmt.Fprintf(w, `{"start":1,"results":[%s]}`, kmsPage(2, 1, "PAGE_102"))
		}
	} else if first {
		fmt.Fprint(w, `{"code":0,"data":{"has_more":true,"page_token":"fresh","items":[{"node_token":"1","obj_token":"1","obj_type":"doc","obj_edit_time":"1"}]}}`)
	} else {
		fmt.Fprint(w, `{"code":0,"data":{"items":[{"node_token":"2","obj_token":"2","obj_type":"doc","obj_edit_time":"1"}]}}`)
	}
}

func checkInventoryContinuation(t *testing.T, kind string) {
	s := example(t)
	_, _, topic := s.textQuestion()
	q := switchRequest(topic, "R2")
	c := &continuationHTTP{}
	remote := tenant(t, c.serve)
	base, rootKey, prefix := remote.URL, "111", ""
	if kind == "confluence" {
		base += "/wiki"
		rootKey = "SUPPORT"
		prefix = "page:"
	}
	root := s.connect(kind, base, rootKey)
	s.pullCount(root, 2)
	s.decision(q, "certain", "开")
	old := s.remote(root)
	head, tail := old[prefix+"1"].SourceId, old[prefix+"2"].SourceId
	previous, err := s.work.Read(t.Context(), s.space, tail, "")
	checkCall(t, err)
	for _, stage := range []struct {
		status, at int32
		visible    bool
	}{
		{http.StatusServiceUnavailable, 1, true},
		{http.StatusForbidden, 2, false},
		{http.StatusNotFound, 1, false},
	} {
		c.status.Store(stage.status)
		c.denyAt.Store(stage.at)
		c.visits.Store(0)
		if _, _, err = s.work.Sync(t.Context(), root.ID.String(), false); err == nil {
			t.Fatal("incomplete inventory reported success")
		}
		s.decision(q, "pending", "")
		assertCurrentMirror(s, biz.Snapshot{ID: head}, "PAGE_101", true)
		assertCurrentMirror(s, biz.Snapshot{ID: tail}, "PAGE_102", stage.visible)
		_, err = s.work.Read(t.Context(), s.space, tail, previous.Cursor)
		if (err == nil) != stage.visible {
			t.Fatal("historical read failed the current permission check", err)
		}
	}
	c.status.Store(0)
	s.pullCount(root, 0)
	s.decision(q, "certain", "开")
	restored := s.remote(root)
	if restored[prefix+"1"].SourceId != head || restored[prefix+"2"].SourceId != tail {
		t.Fatal("an incomplete page permanently retired a source")
	}
	assertCurrentMirror(s, biz.Snapshot{ID: tail}, "PAGE_102", true)
}
