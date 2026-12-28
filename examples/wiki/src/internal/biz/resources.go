package biz

import (
	"context"
	"net"
	stdhttp "net/http"
	"net/url"
	"strings"

	space "example.com/wiki/internal/biz/contracts/space"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// Never expose development reset links over gRPC, a proxy or a remote host.
func (work *Workspace) ListDevLetters(ctx context.Context, _ *space.ListDevLettersRequest) (*space.ListDevLettersResponse, error) {
	req, ok := http.RequestFromServerContext(ctx)
	if !ok || req == nil || !DevMailbox() || !localMailboxRequest(req) {
		return nil, errors.NotFound("NOT_FOUND", "not found")
	}
	reply := &space.ListDevLettersResponse{}
	for _, letter := range LocalLetters() {
		reply.Letters = append(reply.Letters, &space.DevLetter{To: letter.To, Subject: letter.Subject, Link: letter.Link})
	}
	return reply, nil
}

func localMailboxRequest(req *stdhttp.Request) bool {
	if req.Header.Get("X-Wiki-Dev") != "local" {
		return false
	}
	host, _, _ := net.SplitHostPort(req.RemoteAddr)
	name := (&url.URL{Host: req.Host}).Hostname()
	if !net.ParseIP(host).IsLoopback() || (!net.ParseIP(name).IsLoopback() && !strings.EqualFold(name, "localhost")) {
		return false
	}
	for key := range req.Header {
		key = strings.ToLower(key)
		if key == "forwarded" || key == "via" || key == "x-real-ip" || strings.HasPrefix(key, "x-forwarded-") {
			return false
		}
	}
	return true
}

func (work *Workspace) Download(ctx context.Context, values url.Values) ([]byte, string, string, error) {
	if !ValidLink(values) {
		return nil, "", "", Denied()
	}
	snap, err := work.Read(ctx, values.Get("space"), values.Get("id"), values.Get("version"))
	if err != nil {
		return nil, "", "", err
	}
	if values.Get("kind") == "asset" {
		body, err := snap.Image()
		return body, "", snap.MediaType(), err
	}
	return []byte(snap.Content), "source.md", "text/markdown; charset=utf-8", nil
}
