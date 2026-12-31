package server

import (
	"context"
	"io/fs"
	"log/slog"
	"sync"

	"example.com/todo/internal/apphost"

	todov1 "example.com/todo/api/todo/v1"
	"example.com/todo/internal/domain"
	"example.com/todo/internal/service"
	"example.com/todo/internal/workers"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc"
)

// Registrar binds all public services, policy middlewares, custom routes, and optional web assets to Kratos servers.
type Registrar struct {
	chainOnce sync.Once
	chain     []middleware.Middleware
	opts      *ServerOptions
	// WrapGRPCRegistrar optionally instruments registration at startup.
	// Configure it before creating the server.
	WrapGRPCRegistrar func(grpc.ServiceRegistrar) grpc.ServiceRegistrar
	todo              *service.TodoService
}

// NewRegistrar creates a Registrar with ServerOptions hooks and all generated public service handlers.
func NewRegistrar(opts *ServerOptions, todo *service.TodoService, runtimes ...*workers.Runtime) *Registrar {
	if opts != nil {
		for _, rt := range runtimes {
			opts.ExtraServers = append(opts.ExtraServers, rt)
		}
	}
	return &Registrar{
		opts: opts,
		todo: todo,
	}
}

// RegisterHTTP registers all public services, custom routes, and optional static web UI.
func (r *Registrar) RegisterHTTP(srv *http.Server) {
	r.registerConnect(srv)
	todov1.RegisterTodoServiceHTTPServer(srv, r.todo)
	if r.opts != nil && r.opts.ExtraHTTPRoutes != nil {
		r.opts.ExtraHTTPRoutes(srv)
	}
}

// RegisterGRPC registers all public services on the gRPC server.
func (r *Registrar) RegisterGRPC(srv grpc.ServiceRegistrar, chain ...middleware.Middleware) {
	if r.WrapGRPCRegistrar != nil {
		srv = r.WrapGRPCRegistrar(srv)
	}
	todov1.RegisterTodoServiceServer(srv, r.todo)
}

// requestChain shares policy state across HTTP, Connect and gRPC. Extra
// application middleware can install credentials before policy evaluation.
func (r *Registrar) requestChain(v middleware.Middleware, extra ...middleware.Middleware) []middleware.Middleware {
	chain := []middleware.Middleware{recovery.Recovery()}
	chain = append(chain, extra...)
	chain = append(chain, apphost.ValidateAfterAuth(v, hasRequestPolicy))
	return append(chain, r.Middlewares()...)
}

func hasRequestPolicy(op string) bool {
	if _, ok := todov1.TodoServicePolicies[op]; ok {
		return true
	}
	return false
}

// Middlewares shares rate limits, cache invalidation and idempotency across transports.
func (r *Registrar) Middlewares() []middleware.Middleware {
	r.chainOnce.Do(func() {
		r.chain = []middleware.Middleware{
			r.todoMiddleware(),
		}
	})
	return r.chain
}

func (r *Registrar) todoMiddleware() middleware.Middleware {
	cfg := todov1.TodoServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (todov1.TodoServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return todov1.TodoServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p todov1.TodoServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return todov1.NewTodoServiceMiddleware(cfg)
}

func NewWebOptions(logger *slog.Logger, app domain.Application, assets fs.FS) *ServerOptions {
	opts := NewServerOptions(logger, app)
	if assets != nil {
		routes := opts.ExtraHTTPRoutes
		opts.ExtraHTTPRoutes = func(srv *http.Server) {
			if routes != nil {
				routes(srv)
			}
			apphost.RegisterStatic(srv, assets)
		}
	}
	return opts
}
