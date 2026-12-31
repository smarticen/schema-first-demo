package integration

import (
	"bytes"
	space "example.com/wiki/internal/domain/contracts/space"
	"net/url"
	"strings"
	"testing"

	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/biz"
	"github.com/xuri/excelize/v2"
)

func sampleBook(t *testing.T, code string) []byte {
	t.Helper()
	x := excelize.NewFile()
	defer x.Close()
	for _, sheet := range []string{"上海", "杭州"} {
		_, err := x.NewSheet(sheet)
		checkCall(t, err)
		for coord, v := range map[string]string{"A1": "报表", "B1": "识别码", "B2": sheet + code} {
			checkCall(t, x.SetCellStr(sheet, coord, v))
		}
	}
	buf, err := x.WriteToBuffer()
	checkCall(t, err)
	return buf.Bytes()
}

func TestWorkbookUploadHistory(t *testing.T) {
	s := example(t)
	raw := sampleBook(t, "SKU_155")
	req := &wiki.UploadDocumentRequest{SpaceId: s.space, Filename: "报表.xlsx", Content: raw}
	out, err := s.work.UploadDocument(t.Context(), req)
	checkCall(t, err)
	if out.Parts != 4 {
		t.Fatal(out)
	}
	got := s.query(&retrieval.SearchKnowledgeRequest{Query: "SKU_155"})
	if len(got.RawHits) != 2 || !strings.Contains(got.RawHits[0].Locator, "range=A2:B2") {
		t.Fatal(got)
	}
	s.refresh("succeeded")
	if hit := s.query(&retrieval.SearchKnowledgeRequest{Query: "杭州SKU_155"}); len(hit.WikiHits) == 0 {
		t.Fatal("missing wiki")
	}
	id := out.Id
	anchor := "sheet=上海&cell=B2"
	result, err := s.work.ReadRawSource(t.Context(), &retrieval.ReadRawSourceRequest{SpaceId: s.space, SourceId: id, Version: out.Version, Anchor: anchor})
	checkCall(t, err)
	if result.Content != "B2=上海SKU_155" || result.Locator != anchor || len(result.CitedBy) != 1 {
		t.Fatal(result)
	}
	req.ReplaceId, req.BaseVersion = id, out.Version
	req.Content = sampleBook(t, "SKU_210")
	next, err := s.work.UploadDocument(t.Context(), req)
	checkCall(t, err)
	if _, err = s.work.UploadDocument(t.Context(), req); err == nil {
		t.Fatal("overwrote new file")
	}
	info, err := s.work.GetRawFile(t.Context(), &retrieval.GetRawFileRequest{SpaceId: s.space, FileId: id, Version: out.Version})
	checkCall(t, err)
	if info.LatestVersion != next.Version || info.Version != out.Version || len(info.Locations) != 4 {
		t.Fatal(info)
	}
	u, err := url.Parse(info.DownloadUrl)
	checkCall(t, err)
	if _, _, _, err = s.work.Download(t.Context(), u.Query()); err == nil {
		t.Fatal("unauthenticated download")
	}
	key, token, err := s.work.Issue(t.Context(), s.space, "test", []string{"retrieval:read"})
	checkCall(t, err)
	ticket, err := s.work.AuthorizeDownload(t.Context(), u.Query(), "", "Bearer "+token)
	checkCall(t, err)
	file, name, mime, err := s.work.Download(ticket, u.Query())
	checkCall(t, err)
	if !bytes.Equal(raw, file) || name != req.Filename || !strings.Contains(mime, "spreadsheet") {
		t.Fatal("download did not preserve cited bytes")
	}
	other := u.Query()
	other.Set("version", next.Version)
	if _, _, _, err = s.work.Download(ticket, other); err == nil {
		t.Fatal("download grant retargeted")
	}
	_, err = s.work.RevokeAgentToken(t.Context(), &space.RevokeAgentTokenRequest{SpaceId: s.space, TokenId: key})
	checkCall(t, err)
	if _, _, _, err = s.work.Download(ticket, u.Query()); err == nil {
		t.Fatal("in-flight grant survived revocation")
	}
	_, token, err = s.work.Issue(t.Context(), s.space, "test2", []string{"retrieval:read"})
	checkCall(t, err)
	ticket, err = s.work.AuthorizeDownload(t.Context(), u.Query(), "", "Bearer "+token)
	checkCall(t, err)
	_, err = s.work.SaveItem(t.Context(), s.space, biz.LibraryItem{ID: id}, true, nil)
	checkCall(t, err)
	if _, _, _, err = s.work.Download(ticket, u.Query()); err == nil {
		t.Fatal("revoked version accessible")
	}
}

func TestOneMediaObjectIndependentGrants(t *testing.T) {
	l, f, owner, _ := newLiveTest(t)
	gif, _ := testAnimation(t)
	req := &wiki.UploadDocumentRequest{SpaceId: l.space, Filename: "图片.md", Content: []byte("![图一](" + gif + ")\n\n![图二](" + gif + ")")}
	first, err := l.work.UploadDocument(l.ctx, req)
	checkCall(t, err)
	second, err := l.work.UploadDocument(l.ctx, req)
	checkCall(t, err)
	var count int
	checkCall(t, f.db.QueryRowContext(l.ctx, "SELECT count(*) FROM document_objects WHERE space_id=?", l.space).Scan(&count))
	if count != 2 {
		t.Fatal("bytes not deduplicated", count)
	}
	share, err := l.work.ShareMedia(l.ctx, &retrieval.ShareMediaRequest{SpaceId: l.space, AssetId: first.Id + "~2", Version: first.Version, Enabled: true})
	checkCall(t, err)
	l.checkHTTP("GET", share.Url, "", "", "", 200)
	l.checkHTTP("GET", strings.Replace(share.Url, first.Id+"~2", first.Id, 1), "", "", "", 403)
	_, err = l.work.SaveItem(l.ctx, l.space, biz.LibraryItem{ID: first.Id}, true, nil)
	checkCall(t, err)
	l.checkHTTP("GET", share.Url, "", "", "", 403)
	asset, err := l.work.GetRawAsset(l.ctx, &retrieval.GetRawAssetRequest{SpaceId: l.space, AssetId: second.Id + "~2", Version: second.Version})
	checkCall(t, err)
	if asset.Anchor != "p2" || !asset.IsAnimated {
		t.Fatal(asset)
	}
	l.checkHTTP("GET", asset.SignedUrl, "", owner, "", 200)
}
