package spacev1

import (
	context "context"
	sha256 "crypto/sha256"
	rbac "example.com/wiki/api/space/v1/rbac"
	fmt "fmt"
	errors "github.com/go-kratos/kratos/v3/errors"
	middleware "github.com/go-kratos/kratos/v3/middleware"
	transport "github.com/go-kratos/kratos/v3/transport"
	simplelru "github.com/hashicorp/golang-lru/v2/simplelru"
	proto "google.golang.org/protobuf/proto"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	slog "log/slog"
	slices "slices"
	strings "strings"
	sync "sync"
	time "time"
)

// SpaceServicePrincipal represents an authenticated caller returned by SpaceServiceAuthFunc.
type SpaceServicePrincipal struct {
	ID          string
	Roles       []string
	Permissions []string
	Scopes      []string
	Metadata    map[string]string
}

type ctxKeySpaceServicePrincipal struct{}

// ContextWithSpaceServicePrincipal stores the authenticated principal in ctx.
func ContextWithSpaceServicePrincipal(ctx context.Context, p SpaceServicePrincipal) context.Context {
	return context.WithValue(ctx, ctxKeySpaceServicePrincipal{}, p)
}

// SpaceServicePrincipalFromContext retrieves the authenticated principal from ctx.
func SpaceServicePrincipalFromContext(ctx context.Context) (SpaceServicePrincipal, bool) {
	p, ok := ctx.Value(ctxKeySpaceServicePrincipal{}).(SpaceServicePrincipal)
	return p, ok
}

// SpaceServiceAuthFunc authenticates a Kratos transport request.
type SpaceServiceAuthFunc func(ctx context.Context, headers transport.Header) (SpaceServicePrincipal, error)

// SpaceServiceMethodPolicy holds the application policy for one RPC operation.
type SpaceServiceMethodPolicy struct {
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

// SpaceServicePolicies maps Kratos operation names to their declared policies.
var SpaceServicePolicies = map[string]SpaceServiceMethodPolicy{
	"/space.v1.SpaceService/ListDevLetters": {
		Public: true,
	},
	"/space.v1.SpaceService/ForgotPassword": {
		Public: true,
	},
	"/space.v1.SpaceService/ResetPassword": {
		Public: true,
	},
	"/space.v1.SpaceService/RegisterAccount": {
		Public: true,
	},
	"/space.v1.SpaceService/LoginAccount": {
		Public: true,
	},
	"/space.v1.SpaceService/CurrentAccount": {
		Public: false,
	},
	"/space.v1.SpaceService/LogoutAccount": {
		Public: false,
	},
	"/space.v1.SpaceService/ChangePassword": {
		Public: false,
	},
	"/space.v1.SpaceService/ListMembers": {
		Public:      false,
		Permissions: []string{"space:read"},
		Roles:       []string{"viewer"},
		ScopeField:  "space_id",
	},
	"/space.v1.SpaceService/ManageMember": {
		Public:      false,
		Permissions: []string{"space:write"},
		ScopeField:  "space_id",
	},
	"/space.v1.SpaceService/CreateSpace": {
		Public:      false,
		Permissions: []string{"space:create"},
		Idempotent:  true,
		AuditLog:    true,
		Transaction: "tx",
	},
	"/space.v1.SpaceService/GetSpace": {
		Public:      false,
		Permissions: []string{"space:read"},
	},
	"/space.v1.SpaceService/ListSpaces": {
		Public:      false,
		Permissions: []string{"space:read"},
	},
	"/space.v1.SpaceService/UpdateSpace": {
		Public:      false,
		Permissions: []string{"space:write"},
		AuditLog:    true,
	},
	"/space.v1.SpaceService/DeleteSpace": {
		Public:      false,
		Permissions: []string{"space:delete"},
		AuditLog:    true,
	},
	"/space.v1.SpaceService/InviteMember": {
		Public:      false,
		Permissions: []string{"space:write"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
	"/space.v1.SpaceService/AcceptInvitation": {
		Public:      false,
		Permissions: []string{"space:join"},
	},
	"/space.v1.SpaceService/MySpaces": {
		Public:      false,
		Permissions: []string{"space:read"},
	},
	"/space.v1.SpaceService/IssueAgentToken": {
		Public:      false,
		Permissions: []string{"space:token"},
		ScopeField:  "space_id",
		AuditLog:    true,
	},
	"/space.v1.SpaceService/ListAgentTokens": {
		Public:      false,
		Permissions: []string{"space:token"},
		ScopeField:  "space_id",
	},
	"/space.v1.SpaceService/RevokeAgentToken": {
		Public:      false,
		Permissions: []string{"space:token"},
		ScopeField:  "space_id",
		AuditLog:    true,
		Transaction: "atomic",
	},
}

// SpaceServicePolicyConfig configures the generated SpaceService policy middleware.
type SpaceServicePolicyConfig struct {
	Auth                SpaceServiceAuthFunc
	AuthorizeScope      func(ctx context.Context, principal SpaceServicePrincipal, scope string, roles, permissions []string) error
	Validate            func(context.Context, any) error
	Logger              *slog.Logger
	MaxCacheEntries     int
	MaxRateLimitKeys    int
	MaxIdempotencyItems int
	MaxPendingWrites    int // Concurrent distinct idempotency keys per service (default 1024).
	IdempotencyTTL      time.Duration
}

func extractScopeSpaceService(req any, fieldPath string) string {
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

func requestHashSpaceService(req any) string {
	if pm, ok := req.(proto.Message); ok {
		if b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(pm); err == nil {
			sum := sha256.Sum256(b)
			return fmt.Sprintf("%x", sum[:])
		}
	}
	return ""
}

// NewSpaceServiceMiddleware returns a Kratos middleware enforcing SpaceServicePolicies.
func NewSpaceServiceMiddleware(cfg SpaceServicePolicyConfig) middleware.Middleware {
	// The pending and completed entries share one lock. Only completed responses
	// can be evicted. The owner runs on its request goroutine, under Kratos recovery.
	maxIdem := cfg.MaxIdempotencyItems
	if maxIdem <= 0 {
		maxIdem = 4096
	}
	maxPending := cfg.MaxPendingWrites
	if maxPending <= 0 {
		maxPending = 1024
	}
	idemTTL := cfg.IdempotencyTTL
	if idemTTL <= 0 {
		idemTTL = 24 * time.Hour
	}
	type replayEntry struct {
		hash string
		done chan struct{}
		val  any
		err  error
		exp  time.Time
	}
	var idemMu sync.Mutex
	pending := make(map[string]*replayEntry)
	idemStore, _ := simplelru.NewLRU[string, *replayEntry](maxIdem, nil)

	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, policyErr error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, req)
			}
			policy, ok := SpaceServicePolicies[tr.Operation()]
			if !ok {
				return next(ctx, req)
			}
			var principal SpaceServicePrincipal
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
				ctx = ContextWithSpaceServicePrincipal(ctx, principal)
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
				scopeVal = extractScopeSpaceService(req, policy.ScopeField)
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
			// Unlike a read flight, a write must reject a conflicting input immediately,
			// even when the original call is still in progress and will eventually fail.
			var owner *replayEntry
			if hdr := tr.RequestHeader().Get("Idempotency-Key"); policy.Idempotent && hdr != "" {
				if len(hdr) > 256 {
					return nil, errors.BadRequest("INVALID_IDEMPOTENCY_KEY", "idempotency key exceeds 256 bytes")
				}
				key := fmt.Sprintf("%q/%q/%q", tr.Operation(), principal.ID, hdr)
				hash := requestHashSpaceService(req)
				if hash == "" {
					return nil, errors.BadRequest("INVALID_REQUEST", "cannot fingerprint request")
				}
				idemMu.Lock()
				entry := pending[key]
				if entry == nil {
					if cached, ok := idemStore.Get(key); ok && time.Now().Before(cached.exp) {
						entry = cached
					}
				}
				if entry == nil {
					if len(pending) >= maxPending {
						idemMu.Unlock()
						return nil, errors.TooManyRequests("SERVER_BUSY", "server busy")
					}
					owner = &replayEntry{hash: hash, done: make(chan struct{})}
					pending[key] = owner
				}
				idemMu.Unlock()
				if entry != nil {
					if entry.hash != hash {
						return nil, errors.Conflict("IDEMPOTENCY_CONFLICT", "idempotency key used for a different request")
					}
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-entry.done:
					}
					if entry.err != nil {
						return nil, entry.err
					}
					tr.ReplyHeader().Set("X-Idempotency-Replay", "true")
					if m, ok := entry.val.(proto.Message); ok {
						return proto.Clone(m), nil
					}
					return entry.val, nil
				}
				defer func() {
					// A panic propagates to recovery. Do not expose it to waiting callers.
					if owner.err == nil && owner.exp.IsZero() {
						owner.err = errors.InternalServer("INTERNAL", "request failed")
					}
					idemMu.Lock()
					delete(pending, key)
					if owner.err == nil {
						idemStore.Add(key, owner)
					}
					idemMu.Unlock()
					close(owner.done)
				}()
				if owner.err = ctx.Err(); owner.err != nil {
					return nil, owner.err
				}
			}

			res, err := next(ctx, req)
			// Publish a private copy only after invalidating any cached reads. A cancelled
			// caller cannot undo a successful write, so replay stays available.
			if owner != nil {
				owner.err = err
				if err == nil {
					owner.val = res
					if m, ok := res.(proto.Message); ok {
						owner.val = proto.Clone(m)
					}
					owner.exp = time.Now().Add(idemTTL)
				}
			}

			_ = principal
			return res, err
		}
	}
}
