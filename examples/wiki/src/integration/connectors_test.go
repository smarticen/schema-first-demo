package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"example.com/wiki/app/internal/connector"
	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
)

func (s scenario) connect(kind, base, root string) *gen.Source {
	s.Helper()
	s.Setenv("WIKI_PULL_TOKEN", "sample-access")
	registry := map[string]connector.Provider{"tenant": {Kind: kind, Base: base, Web: "https://team.feishu.cn", TokenEnv: "WIKI_PULL_TOKEN", Spaces: []string{s.space}, Roots: []string{root}}}
	raw, err := json.Marshal(registry)
	checkCall(s.T, err)
	s.Setenv("WIKI_CONNECTIONS", string(raw))
	input := &gen.Source{SpaceId: s.space, SourceType: kind, Name: kind, Config: map[string]string{"connection": "tenant", "root": root}}
	doc, err := s.work.CreateSource(s.Context(), input)
	checkCall(s.T, err)
	return doc
}

func (s scenario) remote(doc *gen.Source) map[string]*source.ConnectorItem {
	s.Helper()
	state, err := s.work.DescribeConnector(s.Context(), &source.DescribeConnectorRequest{SpaceId: s.space, SourceId: doc.ID.String()})
	checkCall(s.T, err)
	result := map[string]*source.ConnectorItem{}
	for _, item := range state.Items {
		if item.State == "active" {
			result[item.ExternalId] = item
		}
	}
	return result
}

func (s scenario) pullCount(doc *gen.Source, count int32) {
	s.Helper()
	snap, n, err := s.work.Sync(s.Context(), doc.ID.String(), false)
	checkCall(s.T, err)
	if snap.Cursor == "" || n != count {
		s.Fatalf("synced %d, want %d (%+v)", n, count, snap)
	}
}
func tenant(t *testing.T, serve http.HandlerFunc) *httptest.Server {
	t.Helper()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sample-access" {
			t.Error("missing deployment-provided credentials")
			http.Error(w, "rejected", http.StatusUnauthorized)
			return
		}
		serve(w, r)
	}))
	t.Cleanup(remote.Close)
	return remote
}

func TestHelpMirrorLifecycle(t *testing.T) {
	s := example(t)
	_, gif := testAnimation(t)
	var status atomic.Int32
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		if code := status.Load(); code > 0 {
			w.WriteHeader(int(code))
			return
		}
		switch r.URL.Path {
		case "/help/map.xml":
			fmt.Fprint(w, `<urlset><url><loc>/help/book</loc></url></urlset>`)
		case "/help/book":
			fmt.Fprint(w, `<title>手册</title><nav>导航</nav><h2 id="jump">安装</h2><p>操作说明<img src="/help/demo.gif" alt="演示"></p><a href="./more.md">更多</a><a href="/out">其他</a>`)
		case "/help/more.md":
			fmt.Fprint(w, "设备配置说明")
		case "/help/demo.gif":
			_, _ = w.Write(gif)
		default:
			t.Errorf("out of scope: %s", r.URL)
		}
	})
	doc := s.connect("help", remote.URL+"/help/", "map.xml")
	ctx := s.Context()
	id := doc.ID.String()
	s.refresh("succeeded")
	first := s.remote(doc)
	if len(first) != 2 || len(s.pages()) != 2 {
		t.Fatalf("sync %+v, pages %+v", first, s.pages())
	}
	from := remote.URL + "/help/book"
	old := first[from].SourceId
	snap, err := s.work.Read(ctx, s.space, old, "")
	checkCall(t, err)
	if strings.Contains(snap.Content, "导航") || snap.Locations[0] != "jump" || len(snap.Media) != 1 {
		t.Fatal(snap)
	}
	s.pullCount(doc, 0)
	if err = s.work.DeleteSource(ctx, uuid.MustParse(old)); err == nil {
		t.Fatal("direct child deletion")
	}
	status.Store(503)
	r := s.refresh("partial")
	if r.Failed != 1 || len(s.remote(doc)) != 2 || len(s.pages()) != 2 {
		t.Fatal(r)
	}
	status.Store(403)
	s.refresh("partial")
	if len(s.remote(doc)) != 0 || len(s.pages()) != 0 {
		t.Fatal("withdrawal incomplete")
	}
	status.Store(0)
	s.refresh("succeeded")
	if s.remote(doc)[from].SourceId == old {
		t.Fatal("prior grant restored")
	}
	if _, err = s.work.Read(ctx, s.space, old, snap.Cursor); err == nil {
		t.Fatal("revoked snapshot restored")
	}
	p, err := s.work.PreviewWithdrawal(ctx, &source.PreviewWithdrawalRequest{SpaceId: s.space, SourceId: id})
	checkCall(t, err)
	if p.Documents != 2 || p.Media != 1 || p.Pages != 2 || len(s.pages()) != 2 {
		t.Fatal(p)
	}
	checkCall(t, s.work.DeleteSource(ctx, doc.ID))
	if len(s.pages()) != 0 {
		t.Fatal("pages survived root deletion")
	}
}

func kmsServer(t *testing.T, phase, downloads *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n := phase.Load()
		switch r.URL.Path {
		case "/wiki/rest/api/content":
			if r.URL.Query().Get("spaceKey") != "SUPPORT" {
				t.Error("space filter missing")
			}
			if r.URL.Query().Get("start") == "1" {
				if n == 2 {
					w.WriteHeader(502)
					return
				}
				fmt.Fprint(w, `{"start":1,"results":[]}`)
				return
			}
			fmt.Fprintf(w, `{"start":0,"_links":{"next":"batch2"},"results":[{"id":"24","title":"手册%d","ancestors":[{"id":"4"}],"version":{"number":3},"body":{"view":{"value":"<p>说明文字</p>"}}}]}`, n)
		case "/wiki/rest/api/content/24/child/attachment":
			if n == 2 {
				fmt.Fprint(w, `{"results":[]}`)
				return
			}
			fmt.Fprintf(w, `{"results":[{"id":"92","title":"doc.csv","version":{"number":%d},"_links":{"download":"/download/abc"}}]}`, n+1)
		case "/wiki/download/abc":
			downloads.Add(1)
			if n == 1 {
				fmt.Fprint(w, "\"invalid csv")
				return
			}
			if n == 3 {
				w.WriteHeader(410)
				return
			}
			fmt.Fprint(w, "期数,地区\n第二期,深圳")
		default:
			t.Errorf("unexpected URL: %s", r.URL)
		}
	}
}
func TestKMSAttachmentsAndPagination(t *testing.T) {
	s := example(t)
	var phase, downloads atomic.Int32
	remote := tenant(t, kmsServer(t, &phase, &downloads))
	doc := s.connect("confluence", remote.URL+"/wiki", "SUPPORT")
	s.pullCount(doc, 2)
	prev := s.remote(doc)
	page, attachment := prev["page:24"], prev["attachment:92"]
	if page.Container != "page:4" || attachment.Container != "page:24" {
		t.Fatal(prev)
	}
	s.pullCount(doc, 0)
	if downloads.Load() != 1 {
		t.Fatal("redownloaded unchanged attachment")
	}
	for _, i := range []int32{1, 2} {
		phase.Store(i)
		s.refresh("partial")
		got := s.remote(doc)
		if len(got) != 2 || got[page.ExternalId].SourceId != page.SourceId || got[attachment.ExternalId].Version != attachment.Version {
			t.Fatalf("round %d lost prior document: %+v", i, got)
		}
	}
	phase.Store(3)
	s.refresh("succeeded")
	if len(s.remote(doc)) != 1 || len(s.pages()) != 1 {
		t.Fatal("attachment was retained")
	}
}
func TestLarkBlocks(t *testing.T) {
	s := example(t)
	var calls atomic.Int32
	_, gif := testAnimation(t)
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/wiki/v2/spaces/111/nodes":
			if r.URL.Query().Get("parent_node_token") == "node" {
				fmt.Fprint(w, `{"code":0,"data":{"items":[]}}`)
			} else {
				fmt.Fprint(w, `{"code":0,"data":{"items":[{"node_token":"node","obj_token":"doc","obj_type":"docx","obj_edit_time":"1723","has_child":true,"title":"术语"}]}}`)
			}
		case "/open-apis/docx/v1/documents/doc/blocks":
			calls.Add(1)
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"block_id":"aa","heading1":{"elements":[{"text_run":{"content":"术语约定"}}]}},{"block_id":"bb","text":{"elements":[{"text_run":{"content":"错误 ERR_77"}}]}},{"block_id":"cc","image":{"token":"media"}},{"block_id":"dd","board":{"token":"white"}},{"block_id":"ee","file":{"token":"extra","name":"附录.txt"}}]}}`)
		case "/open-apis/drive/v1/medias/media/download", "/open-apis/board/v1/whiteboards/white/download_as_image":
			_, _ = w.Write(gif)
		case "/open-apis/drive/v1/medias/extra/download":
			fmt.Fprint(w, "附录")
		default:
			t.Error(r.URL)
			w.WriteHeader(404)
		}
	})
	doc := s.connect("feishu", remote.URL, "111")
	s.pullCount(doc, 2)
	s.pullCount(doc, 0)
	nodes := s.remote(doc)
	if len(nodes) != 2 || calls.Load() != 1 {
		t.Fatal(nodes, calls.Load())
	}
	snap, err := s.work.Read(s.Context(), s.space, nodes["node"].SourceId, "")
	checkCall(t, err)
	if snap.Locations[1] != "block=bb" || snap.Origin != "https://team.feishu.cn/wiki/node" || len(snap.Media) != 2 {
		t.Fatal(snap)
	}
}
