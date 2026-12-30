package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

// Only the upstream HTTP endpoints are simulated. Connector traversal, the
// shared XLSX parser, immutable object storage, search and download grants
// use the same application wiring as the other integration scenarios.
type workbookFeed struct {
	books   [2][]byte
	current atomic.Int32
}

func (f *workbookFeed) serve(w http.ResponseWriter, r *http.Request) {
	i := int(f.current.Load())
	switch r.URL.Path {
	case "/open-apis/wiki/v2/spaces/111/nodes":
		fmt.Fprintf(w, `{"code":0,"data":{"items":[{"node_token":"guide","obj_token":"manual","obj_type":"docx","obj_edit_time":"%d","title":"手册"}]}}`, 1700000000+i)
	case "/open-apis/docx/v1/documents/manual/blocks":
		fmt.Fprint(w, `{"code":0,"data":{"items":[{"block_id":"intro","text":{"elements":[{"text_run":{"content":"见随附工作簿"}}]}},{"block_id":"table","file":{"token":"book","name":"报表.xlsx"}}]}}`)
	case "/wiki/rest/api/content":
		// Confluence changes only the attachment revision, not its parent.
		fmt.Fprint(w, `{"results":[{"id":"24","title":"手册","version":{"number":7},"body":{"view":{"value":"<p>见随附工作簿</p>"}}}]}`)
	case "/wiki/rest/api/content/24/child/attachment":
		fmt.Fprintf(w, `{"results":[{"id":"92","title":"报表.xlsx","version":{"number":%d},"_links":{"download":"/download/92"}}]}`, i+1)
	case "/open-apis/drive/v1/medias/book/download", "/wiki/download/92":
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		_, _ = w.Write(f.books[i])
	default:
		http.NotFound(w, r)
	}
}

func TestConnectorWorksheetAttachmentParity(t *testing.T) {
	t.Setenv("WIKI_PG_DSN", "")
	t.Setenv("WIKI_EMBED_URL", "")
	books := [2][]byte{sampleBook(t, "SKU_155"), sampleBook(t, "SKU_210")}
	for _, platform := range []struct{ kind, base, root, parent, file string }{
		{"feishu", "", "111", "guide", "attachment:guide:book"},
		{"confluence", "/wiki", "SUPPORT", "page:24", "attachment:92"},
	} {
		t.Run(platform.kind, func(t *testing.T) {
			s := example(t)
			feed := workbookFeed{books: books}
			remote := tenant(t, feed.serve)
			doc := s.connect(platform.kind, remote.URL+platform.base, platform.root)
			s.pullCount(doc, 2)
			before := s.remote(doc)
			file := before[platform.file]
			if len(before) != 2 || before[platform.parent] == nil || file == nil || file.Kind != "attachment" || file.Container != platform.parent {
				t.Fatalf("missing attachment relationship: %v", before)
			}
			cited := indexedWorkbook(s, file.SourceId, "SKU_155")
			s.pullCount(doc, 0)
			feed.current.Store(1)
			_, _, err := s.work.Sync(t.Context(), doc.ID.String(), false)
			checkCall(t, err)
			after := s.remote(doc)
			next := after[platform.file]
			if next == nil || next.SourceId != file.SourceId || next.Container != file.Container || next.Version == file.Version {
				t.Fatalf("lost attachment identity or independent revision: %v", after)
			}
			page := after[platform.parent]
			if page == nil || page.SourceId != before[platform.parent].SourceId || next.Version == page.Version {
				t.Fatalf("attachment lost its parent or inherited the page revision: %v", after)
			}
			if platform.kind == "confluence" && page.Version != before[platform.parent].Version {
				t.Fatal("replacing an attachment changed an unchanged KMS page")
			}
			latest := indexedWorkbook(s, next.SourceId, "SKU_210")
			if latest == cited || len(s.query(&retrieve.SearchKnowledgeRequest{Query: "SKU_155", SourceId: file.SourceId}).RawHits) != 0 {
				t.Fatal("old row remained in live search")
			}
			checkCitedWorkbook(s, file.SourceId, cited, latest, books[0])
		})
	}
}

// Locate the same coordinate on two distinct sheets from actual search hits.
// A shared document name or coordinate alone must not conflate the sheets.
func indexedWorkbook(s scenario, id, code string) string {
	s.Helper()
	hits := s.query(&retrieve.SearchKnowledgeRequest{Query: code, SourceId: id}).RawHits
	if len(hits) != 2 || hits[0].Version == "" {
		s.Fatalf("missing workbook rows: %v", hits)
	}
	want := map[string]bool{"上海": true, "杭州": true}
	for _, hit := range hits {
		values, err := url.ParseQuery(hit.Locator)
		checkCall(s.T, err)
		sheet := values.Get("sheet")
		if !want[sheet] || values.Get("range") != "A2:B2" || hit.SourceId != id || hit.Version != hits[0].Version {
			s.Fatalf("incorrect sheet or row locator: %v", hit)
		}
		delete(want, sheet)
		cell := "sheet=" + sheet + "&cell=B2"
		got, err := s.work.ReadRawSource(s.Context(), &retrieve.ReadRawSourceRequest{SpaceId: s.space, SourceId: id, Version: hit.Version, Anchor: cell})
		checkCall(s.T, err)
		if got.Content != "B2="+sheet+code || got.Locator != cell || got.Version != hit.Version {
			s.Fatalf("incorrect cell: %v", got)
		}
	}
	return hits[0].Version
}

func checkCitedWorkbook(s scenario, id, cited, latest string, original []byte) {
	s.Helper()
	ctx := s.Context()
	cell, err := s.work.ReadRawSource(ctx, &retrieve.ReadRawSourceRequest{
		SpaceId: s.space, SourceId: id, Version: cited, Anchor: "sheet=上海&cell=B2",
	})
	checkCall(s.T, err)
	if cell.Content != "B2=上海SKU_155" || cell.Version != cited || cell.LatestVersion != latest {
		s.Fatalf("old cell citation was retargeted: %v", cell)
	}
	info, err := s.work.GetRawFile(ctx, &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: id, Version: cited})
	checkCall(s.T, err)
	if info.Version != cited || info.LatestVersion != latest || len(info.Locations) != 4 {
		s.Fatalf("file metadata does not preserve cited version: %v", info)
	}
	ref, err := url.Parse(info.DownloadUrl)
	checkCall(s.T, err)
	_, token, err := s.work.Issue(ctx, s.space, "附件下载", []string{"retrieval:read"})
	checkCall(s.T, err)
	grant, err := s.work.AuthorizeDownload(ctx, ref.Query(), "", "Bearer "+token)
	checkCall(s.T, err)
	body, name, mime, err := s.work.Download(grant, ref.Query())
	checkCall(s.T, err)
	if name != "报表.xlsx" || !strings.Contains(mime, "spreadsheet") || !bytes.Equal(body, original) {
		s.Fatalf("download did not preserve the cited workbook: %s, %s, %d bytes", name, mime, len(body))
	}
}
