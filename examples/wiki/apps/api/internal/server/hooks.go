package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"slices"
	"strings"
	"time"

	"example.com/wiki/internal/domain"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/robfig/cron/v3"
	"google.golang.org/protobuf/proto"
)

// AuthPrincipal is the identity forwarded to policy middleware.
type AuthPrincipal struct {
	ID          string
	Roles       []string
	Permissions []string
	Scopes      []string
	Metadata    map[string]string
}

// ServerOptions provides application-owned extension hooks without editing generated files.
type ServerOptions struct {
	Logger          *slog.Logger
	Auth            func(ctx context.Context, headers transport.Header) (AuthPrincipal, error)
	AuthorizeScope  func(ctx context.Context, principal AuthPrincipal, scope string, roles, permissions []string) error
	ExtraHTTPRoutes func(srv *http.Server)
	ExtraServers    []transport.Server
}

func NewServerOptions(logger *slog.Logger, work domain.Application) *ServerOptions {
	return &ServerOptions{
		Logger: logger,
		Auth: func(ctx context.Context, _ transport.Header) (AuthPrincipal, error) {
			id, roles, permissions, scopes, err := work.Principal(ctx)
			return AuthPrincipal{ID: id, Roles: roles, Permissions: permissions, Scopes: scopes}, err
		},
		AuthorizeScope: func(_ context.Context, p AuthPrincipal, scope string, _, _ []string) error {
			if scope == "" || !slices.Contains(p.Scopes, scope) {
				return errors.Forbidden("ACCESS_DENIED", "scope denied")
			}
			return nil
		},
		ExtraServers: []transport.Server{&scheduler{work: work, engine: cron.New(), logger: logger}},
		ExtraHTTPRoutes: func(srv *http.Server) {
			srv.HandlePrefix(domain.CollaborationPrefix, work.Collaboration())
			RegisterMCPHTTPEndpoint(srv)
			srv.HandleFunc("/downloads", func(writer stdhttp.ResponseWriter, request *stdhttp.Request) {
				writer.Header().Set("Cache-Control", "private, no-store")
				writer.Header().Set("X-Content-Type-Options", "nosniff")
				if request.Method != stdhttp.MethodGet && request.Method != stdhttp.MethodHead {
					writer.Header().Set("Allow", "GET, HEAD")
					stdhttp.Error(writer, "Method not allowed", stdhttp.StatusMethodNotAllowed)
					return
				}
				ctx := request.Context()
				query := request.URL.Query()
				var token string
				if cookie, err := request.Cookie("wiki_session"); err == nil {
					token = cookie.Value
				}
				ctx, err := work.AuthorizeDownload(ctx, query, token, request.Header.Get("Authorization"))
				if err != nil || ctx == nil {
					stdhttp.Error(writer, "Forbidden", stdhttp.StatusForbidden)
					return
				}
				body, name, contentType, err := work.Download(ctx, query)
				if err != nil {
					stdhttp.Error(writer, "Forbidden", stdhttp.StatusForbidden)
					return
				}
				writer.Header().Set("Content-Type", contentType)
				if name != "" {
					writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
				}
				writer = &checkedDownload{ResponseWriter: writer, check: func() error {
					return work.CheckDownload(ctx, query)
				}}
				stdhttp.ServeContent(writer, request, name, time.Time{}, bytes.NewReader(body))
			})
		},
	}
}

// Check the original permission at the HTTP boundary, including range
// responses. Do not expose ReaderFrom or let a large Write skip checks.
type checkedDownload struct {
	stdhttp.ResponseWriter
	check   func() error
	stopped error
}

func (d *checkedDownload) WriteHeader(status int) {
	if d.stopped != nil {
		return
	}
	if d.stopped = d.check(); d.stopped != nil {
		for _, name := range []string{"Content-Type", "Content-Length", "Content-Disposition", "Content-Range", "Accept-Ranges"} {
			d.Header().Del(name)
		}
		status = stdhttp.StatusForbidden
	}
	d.ResponseWriter.WriteHeader(status)
}

func (d *checkedDownload) Write(p []byte) (int, error) {
	var sent int
	for len(p) > 0 {
		if d.stopped == nil {
			d.stopped = d.check()
		}
		if d.stopped != nil {
			return sent, d.stopped
		}
		size := min(len(p), 32<<10)
		n, err := d.ResponseWriter.Write(p[:size])
		sent += n
		if err != nil {
			return sent, err
		}
		if n != size {
			return sent, io.ErrShortWrite
		}
		p = p[n:]
	}
	return sent, nil
}

func access(app domain.Application) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, input any) (any, error) {
			info, ok := transport.FromServerContext(ctx)
			if !ok {
				return nil, errors.Forbidden("ACCESS_DENIED", "missing server context")
			}
			msg, _ := input.(proto.Message)
			if msg == nil {
				return nil, errors.Forbidden("ACCESS_DENIED", "missing request message")
			}
			var token string
			request := stdhttp.Request{Header: stdhttp.Header{"Cookie": {info.RequestHeader().Get("cookie")}}}
			if cookie, err := request.Cookie("wiki_session"); err == nil {
				token = cookie.Value
			}
			state := &domain.SessionState{Token: token}
			ctx = domain.WithSession(ctx, state)
			defer func() {
				if !state.Changed {
					return
				}
				age := 604800
				if state.Token == "" {
					age = -1
				}
				cookie := &stdhttp.Cookie{Name: "wiki_session", Value: state.Token, Path: "/", HttpOnly: true, Secure: true, SameSite: stdhttp.SameSiteStrictMode, MaxAge: age}
				info.ReplyHeader().Set("set-cookie", cookie.String())
			}()
			ctx = domain.WithRPCOperation(ctx, info.Operation())
			ctx, err := app.Authenticate(ctx, msg.ProtoReflect(), token, info.RequestHeader().Get("authorization"))
			if err != nil {
				return nil, err
			}
			operation := info.Operation()
			if operation == "" {
				return nil, errors.Forbidden("ACCESS_DENIED", "missing RPC operation")
			}
			reply, err := next(ctx, input)
			if err != nil {
				return nil, err
			}
			if guard := domain.OperationDeliveryGuard(app, operation); guard != nil {
				response, ok := reply.(proto.Message)
				if !ok || !response.ProtoReflect().IsValid() {
					return nil, errors.InternalServer("MISSING_RESPONSE", "missing response message")
				}
				if err := guard(ctx, msg.ProtoReflect(), response.ProtoReflect()); err != nil {
					return nil, err
				}
			}
			return reply, nil
		}
	}
}

func browserRoutes(app domain.Application) func(stdhttp.Handler) stdhttp.Handler {
	return func(next stdhttp.Handler) stdhttp.Handler {
		return stdhttp.HandlerFunc(func(writer stdhttp.ResponseWriter, request *stdhttp.Request) {
			if request.Header.Get("Sec-Fetch-Site") == "cross-site" && request.Method != "GET" {
				stdhttp.Error(writer, "Forbidden", stdhttp.StatusForbidden)
				return
			}
			if strings.HasPrefix(request.URL.Path, "/v1/") || strings.HasPrefix(request.URL.Path, "/rpc/") {
				writer.Header().Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(writer, request)
		})
	}
}
