package server

import (
	"context"
	"io/fs"
	"log/slog"
	"sync"

	"example.com/wiki/internal/apphost"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	refreshv1 "example.com/wiki/api/refresh/v1"
	embeddingindexv1 "example.com/wiki/api/retrieval/v1"
	sourcev1 "example.com/wiki/api/source/v1"
	spacev1 "example.com/wiki/api/space/v1"
	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/service"
	"example.com/wiki/internal/workers"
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
	space             *service.SpaceService
	meta_schema       *service.MetaSchemaService
	refresh           *service.RefreshService
	source            *service.SourceService
	wiki_page         *service.WikiService
	retrieval         *service.RetrievalService
}

// NewRegistrar creates a Registrar with ServerOptions hooks and all generated public service handlers.
func NewRegistrar(opts *ServerOptions, space *service.SpaceService, meta_schema *service.MetaSchemaService, refresh *service.RefreshService, source *service.SourceService, wiki_page *service.WikiService, retrieval *service.RetrievalService, runtimes ...*workers.Runtime) *Registrar {
	if opts != nil {
		for _, rt := range runtimes {
			opts.ExtraServers = append(opts.ExtraServers, rt)
		}
	}
	return &Registrar{
		opts:        opts,
		space:       space,
		meta_schema: meta_schema,
		refresh:     refresh,
		source:      source,
		wiki_page:   wiki_page,
		retrieval:   retrieval,
	}
}

// RegisterHTTP registers all public services, custom routes, and optional static web UI.
func (r *Registrar) RegisterHTTP(srv *http.Server) {
	r.registerConnect(srv)
	spacev1.RegisterSpaceServiceHTTPServer(srv, r.space)
	metaschemav1.RegisterMetaSchemaServiceHTTPServer(srv, r.meta_schema)
	refreshv1.RegisterRefreshServiceHTTPServer(srv, r.refresh)
	sourcev1.RegisterSourceServiceHTTPServer(srv, r.source)
	wikipagev1.RegisterWikiServiceHTTPServer(srv, r.wiki_page)
	embeddingindexv1.RegisterRetrievalServiceHTTPServer(srv, r.retrieval)
	if r.opts != nil && r.opts.ExtraHTTPRoutes != nil {
		r.opts.ExtraHTTPRoutes(srv)
	}
}

// RegisterGRPC registers all public services on the gRPC server.
func (r *Registrar) RegisterGRPC(srv grpc.ServiceRegistrar, chain ...middleware.Middleware) {
	if r.WrapGRPCRegistrar != nil {
		srv = r.WrapGRPCRegistrar(srv)
	}
	spacev1.RegisterSpaceServiceServer(srv, r.space)
	metaschemav1.RegisterMetaSchemaServiceServer(srv, r.meta_schema)
	refreshv1.RegisterRefreshServiceServer(srv, r.refresh)
	sourcev1.RegisterSourceServiceServer(srv, r.source)
	wikipagev1.RegisterWikiServiceServer(srv, r.wiki_page)
	embeddingindexv1.RegisterRetrievalServiceServer(srv, r.retrieval)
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
	if _, ok := spacev1.SpaceServicePolicies[op]; ok {
		return true
	}
	if _, ok := metaschemav1.MetaSchemaServicePolicies[op]; ok {
		return true
	}
	if _, ok := refreshv1.RefreshServicePolicies[op]; ok {
		return true
	}
	if _, ok := sourcev1.SourceServicePolicies[op]; ok {
		return true
	}
	if _, ok := wikipagev1.WikiServicePolicies[op]; ok {
		return true
	}
	if _, ok := embeddingindexv1.RetrievalServicePolicies[op]; ok {
		return true
	}
	return false
}

// Middlewares shares rate limits, cache invalidation and idempotency across transports.
func (r *Registrar) Middlewares() []middleware.Middleware {
	r.chainOnce.Do(func() {
		r.chain = []middleware.Middleware{
			r.spaceMiddleware(),
			r.meta_schemaMiddleware(),
			r.refreshMiddleware(),
			r.sourceMiddleware(),
			r.wiki_pageMiddleware(),
			r.retrievalMiddleware(),
		}
	})
	return r.chain
}

func (r *Registrar) spaceMiddleware() middleware.Middleware {
	cfg := spacev1.SpaceServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (spacev1.SpaceServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return spacev1.SpaceServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p spacev1.SpaceServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return spacev1.NewSpaceServiceMiddleware(cfg)
}
func (r *Registrar) meta_schemaMiddleware() middleware.Middleware {
	cfg := metaschemav1.MetaSchemaServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (metaschemav1.MetaSchemaServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return metaschemav1.MetaSchemaServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p metaschemav1.MetaSchemaServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return metaschemav1.NewMetaSchemaServiceMiddleware(cfg)
}
func (r *Registrar) refreshMiddleware() middleware.Middleware {
	cfg := refreshv1.RefreshServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (refreshv1.RefreshServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return refreshv1.RefreshServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p refreshv1.RefreshServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return refreshv1.NewRefreshServiceMiddleware(cfg)
}
func (r *Registrar) sourceMiddleware() middleware.Middleware {
	cfg := sourcev1.SourceServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (sourcev1.SourceServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return sourcev1.SourceServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p sourcev1.SourceServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return sourcev1.NewSourceServiceMiddleware(cfg)
}
func (r *Registrar) wiki_pageMiddleware() middleware.Middleware {
	cfg := wikipagev1.WikiServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (wikipagev1.WikiServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return wikipagev1.WikiServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p wikipagev1.WikiServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return wikipagev1.NewWikiServiceMiddleware(cfg)
}
func (r *Registrar) retrievalMiddleware() middleware.Middleware {
	cfg := embeddingindexv1.RetrievalServicePolicyConfig{Validate: validatePolicyRequest}
	if r.opts != nil {
		cfg.Logger = r.opts.Logger
		if r.opts.Auth != nil {
			authFn := r.opts.Auth
			cfg.Auth = func(ctx context.Context, h transport.Header) (embeddingindexv1.RetrievalServicePrincipal, error) {
				p, err := authFn(ctx, h)
				return embeddingindexv1.RetrievalServicePrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, err
			}
		}
		if r.opts.AuthorizeScope != nil {
			scopeFn := r.opts.AuthorizeScope
			cfg.AuthorizeScope = func(ctx context.Context, p embeddingindexv1.RetrievalServicePrincipal, scope string, roles, perms []string) error {
				return scopeFn(ctx, AuthPrincipal{
					ID: p.ID, Roles: p.Roles, Permissions: p.Permissions, Scopes: p.Scopes, Metadata: p.Metadata,
				}, scope, roles, perms)
			}
		}
	}
	return embeddingindexv1.NewRetrievalServiceMiddleware(cfg)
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
