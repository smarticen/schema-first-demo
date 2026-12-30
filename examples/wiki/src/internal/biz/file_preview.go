package biz

import (
	"context"
	"strconv"
	"strings"

	"example.com/wiki/app/internal/ingest"
)

func canonicalPage(key string) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(key, "p"))
	return err == nil && n > 0 && "p"+strconv.Itoa(n) == key
}

func (s Snapshot) previewURL(mime, key string) string {
	if !canonicalPage(key) || ingest.PreviewNumber(mime, s.location(key)) == 0 {
		return ""
	}
	return SignedLink(s.Space, s, "preview") + "&anchor=" + key
}

func (work *Workspace) previewContent(ctx context.Context, s Snapshot, key string) ([]byte, string, string, error) {
	// Resolve the page from the frozen snapshot. A caller cannot supply
	// a filename, a converter filter or a page in another revision.
	if !canonicalPage(key) || s.location(key) == "" {
		return nil, "", "", Denied()
	}
	body, _, mime, err := work.original(ctx, s)
	if err != nil {
		return nil, "", "", err
	}
	picture, err := ingest.Preview(ctx, body, mime, s.location(key))
	return picture, "", "image/png", err
}
