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

// A download permission belongs to this exact query. Recheck it after
// decoding the object, immediately before handing its bytes to ServeContent.
type downloadKey struct{}

func (work *Workspace) AuthorizeDownload(ctx context.Context, values url.Values, token, header string) (context.Context, error) {
	if !ValidLink(values) {
		return nil, Denied()
	}
	ctx = context.WithValue(ctx, downloadKey{}, values.Encode())
	space := values.Get("space")
	if header != "" && !values.Has("share") {
		return work.agentGrant(ctx, header, space, "retrieval:read")
	}
	c, err := work.cut(ctx, space)
	if err != nil {
		return nil, Denied()
	}
	if values.Has("share") {
		if err := work.verifyGrant(ctx, values); err != nil {
			return nil, err
		}
		return context.WithValue(ctx, grantKey{}, grant{id: "share", space: space, at: c}), nil
	}
	user, err := work.Session(ctx, token)
	if err != nil {
		return nil, Denied()
	}
	ctx = WithUser(ctx, user)
	role, err := work.Role(ctx, space)
	if err != nil {
		return nil, Denied()
	}
	g := grant{id: user.principalID(), role: role, space: space, session: digest(token), at: c}
	return context.WithValue(ctx, grantKey{}, g), nil
}

func downloadGrant(ctx context.Context, values url.Values) (grant, error) {
	g, ok := ctx.Value(grantKey{}).(grant)
	if !ok || !ValidLink(values) || ctx.Value(downloadKey{}) != values.Encode() || g.space != values.Get("space") {
		return grant{}, Denied()
	}
	return g, nil
}

// CheckDownload always uses the grant held when the request started. A
// withdrawn grant followed by a new one cannot restart the original stream.
func (work *Workspace) CheckDownload(ctx context.Context, values url.Values) error {
	g, err := downloadGrant(ctx, values)
	if err != nil {
		return err
	}
	if err = work.checkResult(ctx, g, true); err != nil {
		return err
	}
	if values.Has("share") {
		return work.verifyGrant(ctx, values)
	}
	return nil
}

func (work *Workspace) Download(ctx context.Context, values url.Values) ([]byte, string, string, error) {
	if _, err := downloadGrant(ctx, values); err != nil {
		return nil, "", "", err
	}
	body, name, kind, err := work.downloadContent(ctx, values)
	if err != nil {
		return nil, "", "", err
	}
	if err = work.CheckDownload(ctx, values); err != nil {
		return nil, "", "", err
	}
	return body, name, kind, nil
}

func (work *Workspace) downloadContent(ctx context.Context, values url.Values) ([]byte, string, string, error) {
	read := work.asset
	if values.Get("kind") == "file" || values.Get("kind") == "preview" {
		read = work.Read
	}
	snap, err := read(ctx, values.Get("space"), values.Get("id"), values.Get("version"))
	if err != nil {
		return nil, "", "", err
	}
	if values.Get("kind") == "poster" {
		body, err := snap.Poster()
		return body, "", "image/png", err
	}
	if values.Get("kind") == "asset" {
		body, err := snap.Image()
		return body, "", snap.MediaType(), err
	}
	if values.Get("kind") == "preview" {
		return work.previewContent(ctx, snap, values.Get("anchor"))
	}
	return work.original(ctx, snap)
}
