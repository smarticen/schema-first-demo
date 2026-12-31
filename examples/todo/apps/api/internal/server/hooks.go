package server

import (
	"context"
	"log/slog"
	stdhttp "net/http"
	"slices"
	"strings"

	"example.com/todo/internal/domain"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/http"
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
		ExtraHTTPRoutes: func(srv *http.Server) {
		},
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
