package wikiv1

import (
	context "context"
	rbac "example.com/wiki/api/space/v1/rbac"
	fmt "fmt"
	errors "github.com/go-kratos/kratos/v3/errors"
	middleware "github.com/go-kratos/kratos/v3/middleware"
	transport "github.com/go-kratos/kratos/v3/transport"
	proto "google.golang.org/protobuf/proto"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	slog "log/slog"
	slices "slices"
	strings "strings"
	time "time"
)

// WikiServicePrincipal represents an authenticated caller returned by WikiServiceAuthFunc.
type WikiServicePrincipal struct {
	ID          string
	Roles       []string
	Permissions []string
	Scopes      []string
	Metadata    map[string]string
}

type ctxKeyWikiServicePrincipal struct{}

// ContextWithWikiServicePrincipal stores the authenticated principal in ctx.
func ContextWithWikiServicePrincipal(ctx context.Context, p WikiServicePrincipal) context.Context {
	return context.WithValue(ctx, ctxKeyWikiServicePrincipal{}, p)
}

// WikiServicePrincipalFromContext retrieves the authenticated principal from ctx.
func WikiServicePrincipalFromContext(ctx context.Context) (WikiServicePrincipal, bool) {
	p, ok := ctx.Value(ctxKeyWikiServicePrincipal{}).(WikiServicePrincipal)
	return p, ok
}

// WikiServiceAuthFunc authenticates a Kratos transport request.
type WikiServiceAuthFunc func(ctx context.Context, headers transport.Header) (WikiServicePrincipal, error)

// WikiServiceMethodPolicy holds the application policy for one RPC operation.
type WikiServiceMethodPolicy struct {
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

// WikiServicePolicies maps Kratos operation names to their declared policies.
var WikiServicePolicies = map[string]WikiServiceMethodPolicy{
	// A reader can manage personal lists, without permission to edit the wiki.
	WikiService_CreateReadingList_FullMethodName:     {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	WikiService_GetReadingList_FullMethodName:        {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	WikiService_ListReadingLists_FullMethodName:      {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	WikiService_UpdateReadingList_FullMethodName:     {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	WikiService_DeleteReadingList_FullMethodName:     {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	WikiService_ChangeReadingListPage_FullMethodName: {Permissions: []string{"wiki:read"}, ScopeField: "space_id"},
	"/wiki.v1.WikiService/CreateWikiPage": {
		Public:      false,
		Permissions: []string{"wiki:publish"},
		ScopeField:  "wiki_page.space_id",
	},
	"/wiki.v1.WikiService/GetWikiPage": {
		Public:      false,
		Permissions: []string{"wiki:read"},
	},
	"/wiki.v1.WikiService/ListWikiPages": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/UpdateWikiPage": {
		Public:      false,
		Permissions: []string{"wiki:publish"},
		ScopeField:  "wiki_page.space_id",
	},
	"/wiki.v1.WikiService/DeleteWikiPage": {
		Public:      false,
		Permissions: []string{"wiki:publish"},
		AuditLog:    true,
	},
	"/wiki.v1.WikiService/ReadPublishedPage": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/BrowseDirectory": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/ListLibrary": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		Roles:       []string{"viewer"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/SaveLibraryItem": {
		Public:      false,
		Permissions: []string{"wiki:write"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/UploadDocument": {
		Public:      false,
		Permissions: []string{"wiki:write"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/WriteCase": {
		Public:      false,
		Permissions: []string{"case:write"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
	"/wiki.v1.WikiService/ListCaseReviews": {
		Public:      false,
		Permissions: []string{"space:token"},
		ScopeField:  "space_id",
		Transaction: "atomic",
	},
	"/wiki.v1.WikiService/ReviewCase": {
		Public:      false,
		Permissions: []string{"space:token"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
	"/wiki.v1.WikiService/DocumentStatus": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/SaveCompleteDocument": {
		Public:      false,
		Permissions: []string{"wiki:write"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
	"/wiki.v1.WikiService/SyncDocument": {
		Public:      false,
		Permissions: []string{"wiki:write"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/SpaceGraph": {
		Public:      false,
		Permissions: []string{"wiki:read"},
		Roles:       []string{"viewer"},
		ScopeField:  "space_id",
	},
	"/wiki.v1.WikiService/GetPageGraph": {
		Public:      false,
		Permissions: []string{"wiki:read"},
	},
	"/wiki.v1.WikiService/ReviewEntry": {
		Public:      false,
		Permissions: []string{"schema:write"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
}

// WikiServicePolicyConfig configures the generated WikiService policy middleware.
type WikiServicePolicyConfig struct {
	Auth                WikiServiceAuthFunc
	AuthorizeScope      func(ctx context.Context, principal WikiServicePrincipal, scope string, roles, permissions []string) error
	Validate            func(context.Context, any) error
	Logger              *slog.Logger
	MaxCacheEntries     int
	MaxRateLimitKeys    int
	MaxIdempotencyItems int
	MaxPendingWrites    int // Concurrent distinct idempotency keys per service (default 1024).
	IdempotencyTTL      time.Duration
}

func extractScopeWikiService(req any, fieldPath string) string {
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

// NewWikiServiceMiddleware returns a Kratos middleware enforcing WikiServicePolicies.
func NewWikiServiceMiddleware(cfg WikiServicePolicyConfig) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, policyErr error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			policy, ok := WikiServicePolicies[tr.Operation()]
			if !ok {
				return next(ctx, req)
			}
			var principal WikiServicePrincipal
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
				ctx = ContextWithWikiServicePrincipal(ctx, principal)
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
				scopeVal = extractScopeWikiService(req, policy.ScopeField)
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
