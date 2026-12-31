package integration

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	space "example.com/wiki/internal/domain/contracts/space"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/server"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
)

type firstWrite struct {
	http.ResponseWriter
	revoke func()
}

func (w *firstWrite) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 && w.revoke != nil {
		w.revoke()
		w.revoke = nil
	}
	return n, err
}

func TestDownloadStopsAtRevocation(t *testing.T) {
	s := example(t)
	ctx := t.Context()
	body := bytes.Repeat([]byte("line one goes here.\n"), 8192)
	doc, err := s.work.UploadDocument(ctx, &wiki.UploadDocumentRequest{
		SpaceId: s.space, Filename: "stream.md", Content: body,
	})
	checkCall(t, err)
	info, err := s.work.GetRawFile(ctx, &retrieval.GetRawFileRequest{
		SpaceId: s.space, FileId: doc.Id, Version: doc.Version,
	})
	checkCall(t, err)
	// Match the application's default HTTP_TIMEOUT. Kratos' bare 1s
	// deadline can expire before the first write under race instrumentation.
	srv := khttp.NewServer(khttp.Timeout(5 * time.Second))
	server.NewServerOptions(slog.Default(), s.work).ExtraHTTPRoutes(srv)
	for _, span := range []string{"", "bytes=100-100000", "bytes=0-40000,70000-120000"} {
		key, token, err := s.work.Issue(ctx, s.space, "reader"+span, []string{"retrieval:read"})
		checkCall(t, err)
		get := func(method string, revoke func()) *httptest.ResponseRecorder {
			req := httptest.NewRequestWithContext(ctx, method, info.DownloadUrl, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			if span != "" {
				req.Header.Set("Range", span)
			}
			out := httptest.NewRecorder()
			srv.ServeHTTP(&firstWrite{ResponseWriter: out, revoke: revoke}, req)
			return out
		}
		valid := get(http.MethodGet, nil)
		want := http.StatusOK
		if span != "" {
			want = http.StatusPartialContent
		}
		if valid.Code != want || valid.Body.Len() < 64000 || (span == "" && !bytes.Equal(valid.Body.Bytes(), body)) {
			t.Fatalf("unexpected clean download %s: %d, length=%d", span, valid.Code, valid.Body.Len())
		}
		revoked := false
		cut := get(http.MethodGet, func() {
			revoked = true
			_, err := s.work.RevokeAgentToken(ctx, &space.RevokeAgentTokenRequest{SpaceId: s.space, TokenId: key})
			checkCall(t, err)
		})
		if !revoked || cut.Code != want || cut.Body.Len() == 0 || cut.Body.Len() > 32<<10 {
			t.Fatalf("download %s was not cut at first write: status=%d, revoked=%t, length=%d", span, cut.Code, revoked, cut.Body.Len())
		}
		if denied := get(http.MethodHead, nil); denied.Code != http.StatusForbidden || denied.Header().Get("Content-Disposition") != "" {
			t.Fatalf("revoked HEAD disclosed the file: %d", denied.Code)
		}
	}
}
