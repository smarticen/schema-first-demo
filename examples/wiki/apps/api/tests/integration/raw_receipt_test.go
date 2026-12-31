package integration

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

// The HTTP provider is simulated. The workflow, parser, observation ledger,
// authorization, object store, retries and search all use the application.
type receiptFixture struct {
	name    string
	version atomic.Int32
	body    atomic.Value
	status  atomic.Int32
}

func (m *receiptFixture) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/wiki/rest/api/content":
		fmt.Fprint(w, `{"start":0,"results":[{"id":"4","title":"说明书","version":{"number":2},"body":{"view":{"value":"<p>MAIN_779</p>"}}}]}`)
	case "/wiki/rest/api/content/4/child/attachment":
		fmt.Fprintf(w, `{"start":0,"results":[{"id":"5","title":%q,"version":{"number":%d},"_links":{"download":"/wiki/files/5"}}]}`, m.name, m.version.Load())
	case "/open-apis/wiki/v2/spaces/111/nodes":
		fmt.Fprintf(w, `{"code":0,"data":{"items":[{"node_token":"file","obj_token":"doc","obj_type":"file","obj_edit_time":"%d","title":%q}]}}`, m.version.Load(), m.name)
	case "/help/index.html":
		fmt.Fprint(w, `<p>MAIN_779</p><a href="./sample.txt">附件</a>`)
	case "/wiki/files/5", "/open-apis/drive/v1/files/doc/download", "/help/sample.txt":
		if code := m.status.Load(); code < 0 {
			w.Header().Set("Content-Length", "300") // short response
		} else if code > 0 {
			w.WriteHeader(int(code))
		}
		_, _ = w.Write(m.body.Load().([]byte))
	default:
		w.WriteHeader(404)
	}
}

func receiptFailure(s scenario, root *domain.Source) {
	s.Helper()
	if _, _, err := s.work.Sync(s.Context(), root.ID.String(), false); err == nil {
		s.Fatal("unresolved original became a successful synchronization")
	}
}

func assertReceipt(s scenario, root *domain.Source, key string, first []byte) {
	s.Helper()
	var count, ordinal, parsed int
	var stored []byte
	var digest string
	checkCall(s.T, s.db.QueryRowContext(s.Context(), `
        SELECT count(*), h.ordinal, h.original_digest, o.content, count(p.digest)
        FROM raw_receipts b JOIN document_objects o USING(space_id,digest)
        JOIN observed_heads h ON h.source_id=b.source_id AND h.external_id=b.external_id
            AND h.revision=b.revision AND h.original_digest=b.digest
        LEFT JOIN observed_parses p ON p.source_id=h.source_id AND p.external_id=h.external_id AND p.revision=h.revision
        WHERE b.space_id=? AND b.source_id=? AND b.external_id=? GROUP BY h.ordinal,h.original_digest,o.content`, s.space, root.ID.String(), key).
		Scan(&count, &ordinal, &digest, &stored, &parsed))
	if count != 1 || ordinal != 9 || parsed != 0 || digest != fmt.Sprintf("%x", sha256.Sum256(first)) || !bytes.Equal(first, stored) {
		s.Fatal("original changed or was promoted to a parsed document", count, ordinal, parsed, digest)
	}
}

func TestUnparsedRemoteRevision(t *testing.T) {
	for _, provider := range []string{"confluence", "feishu"} {
		t.Run(provider, func(t *testing.T) { checkUnparsedRevision(t, provider) })
	}
}

func checkUnparsedRevision(t *testing.T, provider string) {
	s := example(t)
	bad, good := []byte{0xff}, []byte("FILE_779")
	m := receiptFixture{name: "附件.txt"}
	m.version.Store(9)
	base := tenant(t, m.serve).URL
	key, scope := "attachment:5", "SUPPORT"
	if provider == "feishu" {
		key, scope = "file", "111"
		// This file passes MIME sniffing, then fails on frame decoding.
		m.name = "附件.gif"
		bad = []byte("GIF89a")
		_, good = testAnimation(t)
	} else {
		base += "/wiki"
	}
	m.body.Store(bad)
	root := s.connect(provider, base, scope)
	receiptFailure(s, root)
	receiptFailure(s, root)
	assertReceipt(s, root, key, bad)
	m.body.Store(good)
	for _, v := range []int32{9, 8, 9} {
		m.version.Store(v)
		receiptFailure(s, root)
		if s.remote(root)[key] != nil {
			t.Fatal("unverified original registered")
		}
		got := s.query(&retrieve.SearchKnowledgeRequest{Query: "FILE_779", SourceId: root.ID.String()})
		if len(got.RawHits)+len(got.WikiHits) > 0 {
			t.Fatal("unverified text escaped into search", got)
		}
		assertReceipt(s, root, key, bad)
	}
	m.version.Store(10)
	s.pullCount(root, 1)
	if s.remote(root)[key] == nil {
		t.Fatal("new revision did not recover")
	}
	assertReceipt(s, root, key, bad)
}

func TestUnversionedParseReceipt(t *testing.T) {
	s := example(t)
	m := receiptFixture{}
	m.body.Store([]byte{0xff})
	base := tenant(t, m.serve).URL + "/help/"
	root := s.connect("help", base, "index.html")
	for _, b := range []byte{0xff, 0xfe, 0xfe} {
		m.body.Store([]byte{b})
		receiptFailure(s, root)
	}
	key := base + "sample.txt"
	var n, h int
	checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM raw_receipts
        WHERE source_id=? AND external_id=? AND revision=''`, root.ID.String(), key).Scan(&n))
	checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM observed_heads
        WHERE source_id=? AND external_id=?`, root.ID.String(), key).Scan(&h))
	if n != 2 || h != 0 {
		t.Fatal("unversioned files were lost or assigned a common head", n, h)
	}
	m.body.Store([]byte("FILE_779"))
	s.pullCount(root, 1)
	if s.remote(root)[key] == nil {
		t.Fatal("opaque revision did not recover")
	}
}

func TestMissingTransportIsNotAReceipt(t *testing.T) {
	s := example(t)
	m := receiptFixture{name: "附件.txt"}
	m.body.Store([]byte{0xff})
	m.version.Store(9)
	root := s.connect("confluence", tenant(t, m.serve).URL+"/wiki", "SUPPORT")
	for _, code := range []int32{-1, 503, 403} {
		m.status.Store(code)
		_, _, err := s.work.Sync(t.Context(), root.ID.String(), false)
		if code != 403 && err == nil {
			t.Fatal("transport failure went unnoticed")
		}
		var n int
		checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM (
          SELECT source_id,external_id FROM raw_receipts UNION ALL SELECT source_id,external_id FROM observed_heads)
          WHERE source_id=? AND external_id='attachment:5'`, root.ID.String()).Scan(&n))
		if n != 0 {
			t.Fatal("denied or incomplete bytes established an identity", code, n)
		}
	}
	m.status.Store(0)
	m.body.Store([]byte("FILE_779"))
	s.pullCount(root, 1)
}

func TestMissingPageIsNotAReceipt(t *testing.T) {
	for _, provider := range []string{"confluence", "feishu"} {
		t.Run(provider, func(t *testing.T) { checkMissingPage(t, provider) })
	}
}

func checkMissingPage(t *testing.T, provider string) {
	s := example(t)
	var present atomic.Bool
	remote := tenant(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/rest/api/content":
			body := ""
			if present.Load() {
				body = `,"body":{"view":{"value":"<p>RECOVERY_174</p>"}}`
			}
			fmt.Fprintf(w, `{"start":0,"results":[{"id":"4","title":"说明书","version":{"number":2}%s}]}`, body)
		case "/wiki/rest/api/content/4/child/attachment":
			fmt.Fprint(w, `{"start":0,"results":[]}`)
		case "/open-apis/wiki/v2/spaces/111/nodes":
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"node_token":"node","obj_token":"doc","obj_type":"doc","obj_edit_time":"2","title":"说明书"}]}}`)
		case "/open-apis/docx/v1/documents/doc/raw_content":
			content := ""
			if present.Load() {
				content = `"content":"RECOVERY_174"`
			}
			fmt.Fprintf(w, `{"code":0,"data":{%s}}`, content)
		default:
			w.WriteHeader(404)
		}
	})
	base, scope := remote.URL, "111"
	if provider == "confluence" {
		base += "/wiki"
		scope = "SUPPORT"
	}
	root := s.connect(provider, base, scope)
	receiptFailure(s, root)
	var count int
	checkCall(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM (
        SELECT source_id FROM raw_receipts UNION ALL SELECT source_id FROM observed_heads)
        WHERE source_id=?`, root.ID.String()).Scan(&count))
	if count != 0 {
		t.Fatal("missing page was mistaken for a complete empty file")
	}
	present.Store(true)
	s.pullCount(root, 1)
}
