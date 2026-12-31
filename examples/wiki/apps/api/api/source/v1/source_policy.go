package sourcev1

import (
	context "context"
	rbac "example.com/wiki/api/space/v1/rbac"
	fmt "fmt"
	errors "github.com/go-kratos/kratos/v3/errors"
	middleware "github.com/go-kratos/kratos/v3/middleware"
	transport "github.com/go-kratos/kratos/v3/transport"
	http "github.com/go-kratos/kratos/v3/transport/http"
	v2 "github.com/hashicorp/golang-lru/v2"
	rate "golang.org/x/time/rate"
	peer "google.golang.org/grpc/peer"
	proto "google.golang.org/protobuf/proto"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	slog "log/slog"
	net "net"
	slices "slices"
	strings "strings"
	sync "sync"
	time "time"
)

// SourceServicePrincipal represents an authenticated caller returned by SourceServiceAuthFunc.
type SourceServicePrincipal struct {
	ID          string
	Roles       []string
	Permissions []string
	Scopes      []string
	Metadata    map[string]string
}

type ctxKeySourceServicePrincipal struct{}

// ContextWithSourceServicePrincipal stores the authenticated principal in ctx.
func ContextWithSourceServicePrincipal(ctx context.Context, p SourceServicePrincipal) context.Context {
	return context.WithValue(ctx, ctxKeySourceServicePrincipal{}, p)
}

// SourceServicePrincipalFromContext retrieves the authenticated principal from ctx.
func SourceServicePrincipalFromContext(ctx context.Context) (SourceServicePrincipal, bool) {
	p, ok := ctx.Value(ctxKeySourceServicePrincipal{}).(SourceServicePrincipal)
	return p, ok
}

// SourceServiceAuthFunc authenticates a Kratos transport request.
type SourceServiceAuthFunc func(ctx context.Context, headers transport.Header) (SourceServicePrincipal, error)

// SourceServiceMethodPolicy holds the application policy for one RPC operation.
type SourceServiceMethodPolicy struct {
	Public             bool
	Permissions        []string
	Roles              []string
	ScopeField         string
	RateLimitPerMinute int
	RateLimitScope     string
	CacheTTL           time.Duration
	CacheKeyFields     []string
	Idempotent         bool
	AuditLog           bool
	Timeout            time.Duration
	// Workflow metadata. The application owns transactions, retries and compensation.
	Transaction           string
	RetryMaxAttempts      uint32
	RetryInitialBackoffMS uint32
	RetryMaxBackoffMS     uint32
	CompensationMethod    string
}

// SourceServicePolicies maps Kratos operation names to their declared policies.
var SourceServicePolicies = map[string]SourceServiceMethodPolicy{
	"/source.v1.SourceService/CreateSource": {
		Public:      false,
		Permissions: []string{"source:write"},
		ScopeField:  "source.space_id",
		AuditLog:    true,
	},
	"/source.v1.SourceService/GetSource": {
		Public:      false,
		Permissions: []string{"source:read"},
	},
	"/source.v1.SourceService/ListSources": {
		Public:      false,
		Permissions: []string{"source:read"},
		ScopeField:  "space_id",
	},
	"/source.v1.SourceService/UpdateSource": {
		Public:      false,
		Permissions: []string{"source:write"},
		ScopeField:  "source.space_id",
		AuditLog:    true,
	},
	"/source.v1.SourceService/DeleteSource": {
		Public:      false,
		Permissions: []string{"source:write"},
		AuditLog:    true,
	},
	"/source.v1.SourceService/SyncSource": {
		Public:             false,
		Permissions:        []string{"source:sync"},
		RateLimitPerMinute: 20,
		RateLimitScope:     "user",
	},
	"/source.v1.SourceService/ClassifyDocument": {
		Public:      false,
		Permissions: []string{"schema:write"},
		ScopeField:  "space_id",
		AuditLog:    true,
		Transaction: "atomic",
	},
	"/source.v1.SourceService/DescribeConnector": {
		Public:      false,
		Permissions: []string{"source:read"},
		ScopeField:  "space_id",
		Transaction: "atomic",
	},
	"/source.v1.SourceService/PreviewWithdrawal": {
		Public:      false,
		Permissions: []string{"source:write"},
		ScopeField:  "space_id",
		Transaction: "atomic",
	},
}

// SourceServicePolicyConfig configures the generated SourceService policy middleware.
type SourceServicePolicyConfig struct {
	Auth                SourceServiceAuthFunc
	AuthorizeScope      func(ctx context.Context, principal SourceServicePrincipal, scope string, roles, permissions []string) error
	Validate            func(context.Context, any) error
	Logger              *slog.Logger
	MaxCacheEntries     int
	MaxRateLimitKeys    int
	MaxIdempotencyItems int
	MaxPendingWrites    int // Concurrent distinct idempotency keys per service (default 1024).
	IdempotencyTTL      time.Duration
}

func extractScopeSourceService(req any, fieldPath string) string {
	pm, ok := req.(proto.Message)
	if !ok || fieldPath == "" {
		return ""
	}
	cur := pm.ProtoReflect()
	parts := strings.Split(fieldPath, ".")
	for i, part := range parts {
		fd := cur.Descriptor().Fields().ByName(protoreflect.Name(part))
		if fd == nil || (fd.HasPresence() && !cur.Has(fd)) {
			return ""
		}
		if i == len(parts)-1 {
			return fmt.Sprint(cur.Get(fd).Interface())
		}
		if fd.Kind() != protoreflect.MessageKind || !cur.Has(fd) {
			return ""
		}
		cur = cur.Get(fd).Message()
	}
	return ""
}

// NewSourceServiceMiddleware returns a Kratos middleware enforcing SourceServicePolicies.
func NewSourceServiceMiddleware(cfg SourceServicePolicyConfig) middleware.Middleware {
	maxRL := cfg.MaxRateLimitKeys
	if maxRL <= 0 {
		maxRL = 4096
	}
	rlBuckets, _ := v2.New[string, *rate.Limiter](maxRL)
	var rlMu sync.Mutex
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, policyErr error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			policy, ok := SourceServicePolicies[tr.Operation()]
			if !ok {
				return next(ctx, req)
			}
			var principal SourceServicePrincipal
			if policy.AuditLog && cfg.Logger != nil {
				start := time.Now()
				var reqRedacted any
				// Install before authentication and response caching, so denied requests,
				// cache hits and cancellations cannot bypass a method's audit policy.
				defer func() {
					failure := recover()
					cfg.Logger.Info("audit", "operation", tr.Operation(), "actor", principal.ID, "duration_ms", time.Since(start).Milliseconds(), "ok", failure == nil && policyErr == nil, "request", reqRedacted)
					if failure != nil {
						panic(failure)
					}
				}()
			}

			// Authentication and rate limiting share the RPC deadline.

			// Run after committed writes have published their results and
			// before cancel() and audit. Each caller has its own deadline.
			defer func() {
				switch cause := ctx.Err(); cause {
				case context.DeadlineExceeded:
					reply, policyErr = nil, errors.GatewayTimeout("DEADLINE_EXCEEDED", "deadline exceeded").WithCause(cause)
				case context.Canceled:
					reply, policyErr = nil, errors.ClientClosed("CANCELED", "request canceled").WithCause(cause)
				}
			}()
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			// Authentication and RBAC precede message diagnostics.
			if !policy.Public {
				if cfg.Auth == nil {
					return nil, errors.Unauthorized("UNAUTHENTICATED", "authentication required")
				}
				p, err := cfg.Auth(ctx, tr.RequestHeader())
				if cause := ctx.Err(); cause != nil {
					return nil, cause
				}
				if err != nil || p.ID == "" {
					return nil, errors.Unauthorized("UNAUTHENTICATED", "authentication required")
				}
				p.Roles, p.Permissions = rbac.Expand(p.Roles, p.Permissions)
				principal = p
				ctx = ContextWithSourceServicePrincipal(ctx, principal)
				for _, perm := range policy.Permissions {
					if !slices.Contains(p.Permissions, perm) {
						return nil, errors.Forbidden("PERMISSION_DENIED", "missing permission: "+perm)
					}
				}
				if len(policy.Roles) > 0 {
					matched := false
					for _, role := range policy.Roles {
						if slices.Contains(p.Roles, role) {
							matched = true
							break
						}
					}
					if !matched {
						return nil, errors.Forbidden("ROLE_DENIED", "missing required role")
					}
				}
			}

			// Rate limiting
			if policy.RateLimitPerMinute > 0 {
				scopeKey := "global"
				switch policy.RateLimitScope {
				case "user":
					if principal.ID != "" {
						scopeKey = "u:" + principal.ID
					}
				case "ip":
					var addr string
					if r, ok := http.RequestFromServerContext(ctx); ok && r != nil {
						addr = r.RemoteAddr
					} else if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
						addr = p.Addr.String()
					}
					if host, _, err := net.SplitHostPort(addr); err == nil {
						scopeKey = "ip:" + host
					}
				}
				rlKey := tr.Operation() + ":" + scopeKey
				rlMu.Lock()
				lim, exists := rlBuckets.Get(rlKey)
				if !exists {
					lim = rate.NewLimiter(rate.Limit(float64(policy.RateLimitPerMinute)/60.0), policy.RateLimitPerMinute)
					rlBuckets.Add(rlKey, lim)
				}
				rlMu.Unlock()
				if !lim.Allow() {
					return nil, errors.New(429, "RATE_LIMIT_EXCEEDED", "rate limit exceeded")
				}
			}

			if cfg.Validate != nil {
				if err := cfg.Validate(ctx, req); err != nil {
					return nil, err
				}
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			// Extract scope only after message validation.
			var scopeVal string
			if policy.ScopeField != "" {
				scopeVal = extractScopeSourceService(req, policy.ScopeField)
			}
			if !policy.Public && policy.ScopeField != "" {
				if scopeVal == "" || cfg.AuthorizeScope == nil {
					return nil, errors.Forbidden("SCOPE_DENIED", "scope not authorized")
				}
				scopeErr := cfg.AuthorizeScope(ctx, principal, scopeVal, policy.Roles, policy.Permissions)
				if cause := ctx.Err(); cause != nil {
					return nil, cause
				}
				if scopeErr != nil {
					return nil, errors.Forbidden("SCOPE_DENIED", "scope not authorized")
				}
			}
			res, err := next(ctx, req)
			_ = principal
			return res, err
		}
	}
}
