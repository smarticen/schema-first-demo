package v1

import (
	context "context"
	sha256 "crypto/sha256"
	rbac "example.com/todo/api/todo/v1/rbac"
	fmt "fmt"
	errors "github.com/go-kratos/kratos/v3/errors"
	middleware "github.com/go-kratos/kratos/v3/middleware"
	transport "github.com/go-kratos/kratos/v3/transport"
	http "github.com/go-kratos/kratos/v3/transport/http"
	v2 "github.com/hashicorp/golang-lru/v2"
	simplelru "github.com/hashicorp/golang-lru/v2/simplelru"
	singleflight "golang.org/x/sync/singleflight"
	rate "golang.org/x/time/rate"
	peer "google.golang.org/grpc/peer"
	proto "google.golang.org/protobuf/proto"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	slog "log/slog"
	net "net"
	slices "slices"
	sync "sync"
	atomic "sync/atomic"
	time "time"
)

// RedactTodoCreatedEvent returns a log-safe summary without raw request values.
func RedactTodoCreatedEvent(msg *TodoCreatedEvent) map[string]any {
	if msg == nil {
		return nil
	}
	return map[string]any{"title": "[REDACTED]"}
}

// TodoServicePrincipal represents an authenticated caller returned by TodoServiceAuthFunc.
type TodoServicePrincipal struct {
	ID          string
	Roles       []string
	Permissions []string
	Scopes      []string
	Metadata    map[string]string
}

type ctxKeyTodoServicePrincipal struct{}

// ContextWithTodoServicePrincipal stores the authenticated principal in ctx.
func ContextWithTodoServicePrincipal(ctx context.Context, p TodoServicePrincipal) context.Context {
	return context.WithValue(ctx, ctxKeyTodoServicePrincipal{}, p)
}

// TodoServicePrincipalFromContext retrieves the authenticated principal from ctx.
func TodoServicePrincipalFromContext(ctx context.Context) (TodoServicePrincipal, bool) {
	p, ok := ctx.Value(ctxKeyTodoServicePrincipal{}).(TodoServicePrincipal)
	return p, ok
}

// TodoServiceAuthFunc authenticates a Kratos transport request.
type TodoServiceAuthFunc func(ctx context.Context, headers transport.Header) (TodoServicePrincipal, error)

// TodoServiceMethodPolicy holds the application policy for one RPC operation.
type TodoServiceMethodPolicy struct {
	Public             bool
	Permissions        []string
	Roles              []string
	ScopeField         string
	RateLimitPerMinute int
	RateLimitScope     string
	CacheTTL           time.Duration
	CacheKeyFields     []string
	Idempotent         bool
	InvalidatesCache   bool
	ClientStream       bool
	AuditLog           bool
	Timeout            time.Duration
	// Workflow metadata. The application owns transactions, retries and compensation.
	Transaction           string
	RetryMaxAttempts      uint32
	RetryInitialBackoffMS uint32
	RetryMaxBackoffMS     uint32
	CompensationMethod    string
}

// TodoServicePolicies maps Kratos operation names to their declared policies.
var TodoServicePolicies = map[string]TodoServiceMethodPolicy{
	"/todo.v1.TodoService/CreateTodo": {
		Public:             false,
		Permissions:        []string{"todo:write"},
		RateLimitPerMinute: 60,
		RateLimitScope:     "user",
		InvalidatesCache:   true,
		Idempotent:         true,
		AuditLog:           true,
		Timeout:            5000 * time.Millisecond,
	},
	"/todo.v1.TodoService/ListTodos": {
		Public: true,
	},
	"/todo.v1.TodoService/GetTodo": {
		Public:         false,
		Permissions:    []string{"todo:read"},
		CacheTTL:       30 * time.Second,
		CacheKeyFields: []string{"id"},
	},
	"/todo.v1.TodoService/UpdateTodo": {
		Public:           false,
		Permissions:      []string{"todo:write"},
		InvalidatesCache: true,
		AuditLog:         true,
	},
	"/todo.v1.TodoService/DeleteTodo": {
		Public:           false,
		Permissions:      []string{"todo:write"},
		InvalidatesCache: true,
		AuditLog:         true,
	},
}

// TodoServicePolicyConfig configures the generated TodoService policy middleware.
type TodoServicePolicyConfig struct {
	Auth                TodoServiceAuthFunc
	AuthorizeScope      func(ctx context.Context, principal TodoServicePrincipal, scope string, roles, permissions []string) error
	Validate            func(context.Context, any) error
	Logger              *slog.Logger
	MaxCacheEntries     int
	MaxRateLimitKeys    int
	MaxIdempotencyItems int
	MaxPendingWrites    int // Concurrent distinct idempotency keys per service (default 1024).
	IdempotencyTTL      time.Duration
}

// singleflight.Do cannot cancel a waiter. DoChan can, but normally executes fn
// in another goroutine where Kratos recovery doesn't apply and transport state
// may outlive the request. Elect a leader with DoChan and run the actual
// handler synchronously on that leader's request goroutine.
// Waiters can cancel independently. The leader owns its request until fn returns.
func policyFlightTodoService(ctx context.Context, group *singleflight.Group, key string, fn func() (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	selected, finished := make(chan struct{}), make(chan struct{})
	var value any
	var err error
	result := group.DoChan(key, func() (any, error) {
		close(selected)
		<-finished
		return value, err
	})
	select {
	case <-ctx.Done():
		err = ctx.Err()
		close(finished)
		return nil, err
	case r := <-result:
		if cause := ctx.Err(); cause != nil {
			return nil, cause
		}
		return r.Val, r.Err
	case <-selected:
		func() {
			defer func() {
				if cause := recover(); cause != nil {
					err = errors.InternalServer("INTERNAL", "request failed")
					close(finished)
					<-result
					panic(cause)
				}
				close(finished)
			}()
			if err = ctx.Err(); err == nil {
				value, err = fn()
			}
		}()
		<-result
		return value, err
	}
}

func requestHashTodoService(req any) string {
	if pm, ok := req.(proto.Message); ok {
		if b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(pm); err == nil {
			sum := sha256.Sum256(b)
			return fmt.Sprintf("%x", sum[:])
		}
	}
	return ""
}

// NewTodoServiceMiddleware returns a Kratos middleware enforcing TodoServicePolicies.
func NewTodoServiceMiddleware(cfg TodoServicePolicyConfig) middleware.Middleware {
	maxRL := cfg.MaxRateLimitKeys
	if maxRL <= 0 {
		maxRL = 4096
	}
	rlBuckets, _ := v2.New[string, *rate.Limiter](maxRL)
	var rlMu sync.Mutex
	maxCache := cfg.MaxCacheEntries
	if maxCache <= 0 {
		maxCache = 1024
	}
	cache, _ := v2.New[string, struct {
		val any
		exp time.Time
	}](maxCache)
	var cacheVersion atomic.Uint64
	var writers atomic.Int64
	var sfGroup singleflight.Group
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
			policy, ok := TodoServicePolicies[tr.Operation()]
			if !ok {
				return next(ctx, req)
			}
			var principal TodoServicePrincipal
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
			if policy.Timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, policy.Timeout)
				defer cancel()
			}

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
				ctx = ContextWithTodoServicePrincipal(ctx, principal)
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

			// Cache
			if policy.CacheTTL > 0 && writers.Load() == 0 {
				version := cacheVersion.Load()
				var keyParts []string
				if len(policy.CacheKeyFields) == 0 {
					hash := requestHashTodoService(req)
					if hash == "" {
						return nil, errors.BadRequest("INVALID_REQUEST", "cannot fingerprint request")
					}
					keyParts = append(keyParts, hash)
				}
				if principal.ID != "" {
					keyParts = append(keyParts, "user="+principal.ID)
				}
				if pm, isMsg := req.(proto.Message); isMsg && len(policy.CacheKeyFields) > 0 {
					mr := pm.ProtoReflect()
					for _, kf := range policy.CacheKeyFields {
						if fd := mr.Descriptor().Fields().ByName(protoreflect.Name(kf)); fd != nil {
							keyParts = append(keyParts, fmt.Sprintf("%s:%t:%v", kf, mr.Has(fd), mr.Get(fd).Interface()))
						}
					}
				}
				cacheKey := fmt.Sprintf("%q/%d/%q", tr.Operation(), version, keyParts)
				if entry, found := cache.Get(cacheKey); found && time.Now().Before(entry.exp) {
					tr.ReplyHeader().Set("X-Cache", "HIT")
					if pm, isMsg := entry.val.(proto.Message); isMsg {
						return proto.Clone(pm), nil
					}
					return entry.val, nil
				}
				val, err := policyFlightTodoService(ctx, &sfGroup, cacheKey, func() (any, error) {
					if entry, found := cache.Get(cacheKey); found && time.Now().Before(entry.exp) {
						return entry.val, nil
					}
					res, err := next(ctx, req)
					if err != nil {
						return nil, err
					}
					if pm, ok := res.(proto.Message); ok {
						res = proto.Clone(pm)
					}
					cache.Add(cacheKey, struct {
						val any
						exp time.Time
					}{val: res, exp: time.Now().Add(policy.CacheTTL)})
					return res, nil
				})
				if err != nil {
					return nil, err
				}
				tr.ReplyHeader().Set("X-Cache", "MISS")
				if pm, isMsg := val.(proto.Message); isMsg {
					return proto.Clone(pm), nil
				}
				return val, nil
			}

			// An in-flight read may finish after a write. Include a generation
			// number in its key, so it cannot repopulate the current generation.
			if policy.ClientStream {
				writers.Add(1)
				defer writers.Add(-1)
			}
			// Unlike a read flight, a write must reject a conflicting input immediately,
			// even when the original call is still in progress and will eventually fail.
			var owner *replayEntry
			if hdr := tr.RequestHeader().Get("Idempotency-Key"); policy.Idempotent && hdr != "" {
				if len(hdr) > 256 {
					return nil, errors.BadRequest("INVALID_IDEMPOTENCY_KEY", "idempotency key exceeds 256 bytes")
				}
				key := fmt.Sprintf("%q/%q/%q", tr.Operation(), principal.ID, hdr)
				hash := requestHashTodoService(req)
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
			if policy.InvalidatesCache && (err == nil || policy.ClientStream) {
				cacheVersion.Add(1)
			}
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
