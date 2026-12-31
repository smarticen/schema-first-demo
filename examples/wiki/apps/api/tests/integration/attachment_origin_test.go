package integration

import (
	"net/url"
	"strings"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
)

func originalDownload(s scenario, link, token string) ([]byte, string, string, error) {
	s.Helper()
	parsed, err := url.Parse(link)
	checkCall(s.T, err)
	req := parsed.Query()
	ctx, err := s.work.AuthorizeDownload(s.Context(), req, "", "Bearer "+token)
	checkCall(s.T, err)
	return s.work.Download(ctx, req)
}

func TestMissingAttachmentCannotBecomeTextExport(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	var provider revisionFixture
	root := provider.connect(s)
	s.pullCount(root, 2)
	attachment := s.remote(root)["attachment:5"]
	if attachment == nil {
		t.Fatal("missing connector attachment")
	}
	req := &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: attachment.SourceId}
	file, err := s.work.GetRawFile(ctx, req)
	checkCall(t, err)
	_, token, err := s.work.Issue(ctx, s.space, "原件检查", []string{"retrieval:read"})
	checkCall(t, err)
	data, name, _, err := originalDownload(s, file.DownloadUrl, token)
	checkCall(t, err)
	if name != "附件.txt" || string(data) != "FILE_779" {
		t.Fatal(name, string(data))
	}

	// Lose only the link to the object. The saved text, provider ID and
	// revision still exist. Neither a fresh lookup nor a previously issued
	// download address may return a synthesized Markdown replacement.
	_, err = s.db.ExecContext(ctx, "DELETE FROM file_revisions WHERE source_id=? AND cursor=?", req.FileId, file.Version)
	checkCall(t, err)
	for _, version := range []string{"", file.Version} {
		req.Version = version
		if info, err := s.work.GetRawFile(ctx, req); err == nil || info != nil {
			t.Fatal("invented a replacement file", info)
		}
	}
	if b, _, _, err := originalDownload(s, file.DownloadUrl, token); err == nil || len(b) != 0 {
		t.Fatal("substituted a parsed excerpt", string(b))
	}
	// Legacy mirrors can lack the parser's file signature.
	_, err = s.db.ExecContext(ctx, s.statement(`UPDATE source_metadata SET attributes=json_remove(attributes,'$."@file_hash"') WHERE source_id=? AND cursor=?`, `UPDATE source_metadata SET attributes=(attributes::jsonb - '@file_hash')::text WHERE source_id=? AND cursor=?`), req.FileId, file.Version)
	checkCall(t, err)
	if _, err = s.work.GetRawFile(ctx, req); err == nil {
		t.Fatal("legacy mirror lost its original binding")
	}
}

func TestMarkdownObjectAndOrdinaryTextExport(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	const text = "RECEIPT_461"
	raw, err := s.work.UploadDocument(ctx, &wiki.UploadDocumentRequest{SpaceId: s.space, Filename: "上传.md", Content: []byte(text)})
	checkCall(t, err)
	file, err := s.work.GetRawFile(ctx, &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: raw.Id, Version: raw.Version})
	checkCall(t, err)
	_, token, err := s.work.Issue(ctx, s.space, "原件检查", []string{"retrieval:read"})
	checkCall(t, err)
	data, name, _, err := originalDownload(s, file.DownloadUrl, token)
	checkCall(t, err)
	if name != "上传.md" || string(data) != text {
		t.Fatal(name, string(data))
	}

	// A projection byte-for-byte equal to the original cannot mask an
	// object that no longer matches its digest.
	_, err = s.db.ExecContext(ctx, `UPDATE document_objects SET content=? WHERE space_id=? AND digest=?`, []byte("RECEIPT_462"), s.space, file.Sha256)
	checkCall(t, err)
	if b, _, _, err := originalDownload(s, file.DownloadUrl, token); err == nil || len(b) != 0 {
		t.Fatal("skipped the object digest check", string(b))
	}

	doc := s.source("普通原稿", text, nil, nil)
	snap, _, err := s.work.Sync(ctx, doc.ID.String(), false)
	checkCall(t, err)
	ordinary, err := s.work.GetRawFile(ctx, &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: doc.ID.String(), Version: snap.Cursor})
	checkCall(t, err)
	data, name, mime, err := originalDownload(s, ordinary.DownloadUrl, token)
	checkCall(t, err)
	if name != "普通原稿.md" || !strings.HasPrefix(mime, "text/markdown") || string(data) != text || ordinary.Sha256 != file.Sha256 {
		t.Fatal("ordinary snapshot export was lost", name, mime, string(data))
	}
}
