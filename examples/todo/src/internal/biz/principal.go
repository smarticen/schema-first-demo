package biz

import (
	"context"
	"crypto/subtle"
	"net"
	stdhttp "net/http"
	"net/url"
	"strings"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/http"
)

// Principal only accepts this service's token or a direct local browser request.
func (app *application) Principal(ctx context.Context) (string, []string, []string, []string, error) {
	tr, ok := transport.FromServerContext(ctx)
	if ok && strings.HasPrefix(tr.Operation(), "/todo.v1.TodoService/") {
		headers := tr.RequestHeader()
		auth := headers.Get("Authorization")
		switch {
		case app.token != "" && subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+app.token)) == 1:
			return "todo-token", nil, []string{"todo:read", "todo:write"}, nil, nil
		case app.local && auth == "" && headers.Get("X-SF-Local") == "1" && localTodoRequest(ctx):
			return "todo-local", nil, []string{"todo:read", "todo:write"}, nil, nil
		}
	}
	return "", nil, nil, nil, kerrors.Unauthorized("UNAUTHENTICATED", "authentication required")
}

func localTodoRequest(ctx context.Context) bool {
	req, ok := http.RequestFromServerContext(ctx)
	if !ok || req == nil {
		return false
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return false
	}
	name := (&url.URL{Host: req.Host}).Hostname()
	if !strings.EqualFold(name, "localhost") && !net.ParseIP(name).IsLoopback() {
		return false
	}
	if forwardedRequest(req.Header) {
		return false
	}
	if site := req.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	origin := req.Header.Get("Origin")
	return origin == "" || origin == scheme+"://"+req.Host
}

func forwardedRequest(header stdhttp.Header) bool {
	for key := range header {
		lower := strings.ToLower(key)
		if lower == "forwarded" || lower == "via" || lower == "x-real-ip" || strings.HasPrefix(lower, "x-forwarded-") {
			return true
		}
	}
	return false
}
