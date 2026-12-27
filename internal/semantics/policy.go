package semantics

import (
	"cmp"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Policy uses the time units of the source schema, independent of Go
// time.Duration and the JavaScript timers serving a particular request.
type Policy struct {
	Public                bool     `json:"public"`
	Permissions           []string `json:"permissions"`
	Roles                 []string `json:"roles"`
	ScopeField            string   `json:"scopeField"`
	TimeoutMS             uint32   `json:"timeoutMs"`
	Idempotent            bool     `json:"idempotent"`
	RateLimit             uint32   `json:"requestsPerMinute"`
	RateScope             string   `json:"rateScope"`
	AuditLog              bool     `json:"auditLog"`
	CacheTtlSeconds       uint32   `json:"cacheTtlSeconds"`
	CacheKeyFields        []string `json:"cacheKeyFields"`
	InvalidatesCache      bool     `json:"invalidatesCache"`
	Transaction           string   `json:"transaction,omitempty"`
	RetryMaxAttempts      uint32   `json:"retryMaxAttempts,omitempty"`
	RetryInitialBackoffMS uint32   `json:"retryInitialBackoffMs,omitempty"`
	RetryMaxBackoffMS     uint32   `json:"retryMaxBackoffMs,omitempty"`
	CompensationMethod    string   `json:"compensationMethod,omitempty"`
}

func (a Policy) Equal(b Policy) bool {
	return a.Public == b.Public && a.ScopeField == b.ScopeField && a.TimeoutMS == b.TimeoutMS &&
		a.Idempotent == b.Idempotent && a.RateLimit == b.RateLimit && a.RateScope == b.RateScope &&
		a.AuditLog == b.AuditLog && a.CacheTtlSeconds == b.CacheTtlSeconds && a.InvalidatesCache == b.InvalidatesCache && a.Transaction == b.Transaction &&
		a.RetryMaxAttempts == b.RetryMaxAttempts && a.RetryInitialBackoffMS == b.RetryInitialBackoffMS &&
		a.RetryMaxBackoffMS == b.RetryMaxBackoffMS && a.CompensationMethod == b.CompensationMethod &&
		slices.Equal(a.Permissions, b.Permissions) && slices.Equal(a.Roles, b.Roles) && slices.Equal(a.CacheKeyFields, b.CacheKeyFields)
}

// MethodPolicy decodes the original options, not the shared sfopts overlay.
// An absent auth message and a present but empty auth message differ.
func MethodPolicy(m *descriptorpb.MethodDescriptorProto) Policy {
	old, _ := proto.GetExtension(m.GetOptions(), v1.E_Method).(*v1.MethodOptions)
	port, _ := proto.GetExtension(m.GetOptions(), v2.E_Port).(*v2.PortOptions)
	p := port.GetPolicy()
	auth, rate, cache := old.GetAuth(), old.GetRateLimit(), old.GetCache()
	o := Policy{
		Public: auth == nil || auth.GetPublic(), ScopeField: auth.GetScopeField(),
		Permissions: append([]string{}, auth.GetPermissions()...), Roles: append([]string{}, auth.GetRoles()...),
		RateLimit: rate.GetRequestsPerMinute(), RateScope: rate.GetScope(),
		CacheTtlSeconds: cache.GetTtlSeconds(), CacheKeyFields: append([]string{}, cache.GetKeyFields()...),
		TimeoutMS:  cmp.Or(p.GetTimeoutMs(), old.GetTimeoutMs()),
		Idempotent: p.GetIdempotent() || old.GetIdempotent(), AuditLog: p.GetAuditLog() || old.GetAuditLog(),
		Transaction:      cmp.Or(p.GetTransaction(), old.GetTransaction()),
		RetryMaxAttempts: p.GetRetry().GetMaxAttempts(), RetryInitialBackoffMS: p.GetRetry().GetInitialBackoffMs(),
		RetryMaxBackoffMS: p.GetRetry().GetMaxBackoffMs(), CompensationMethod: p.GetCompensationMethod(),
	}
	if a := p.GetAuth(); a != nil {
		o.Public, o.ScopeField = a.Public, a.ScopeField
		o.Permissions, o.Roles = append([]string{}, a.Permissions...), append([]string{}, a.Roles...)
	}
	if r := p.GetRateLimit(); r != nil {
		o.RateLimit, o.RateScope = r.RequestsPerMinute, r.Scope
	}
	if c := p.GetCache(); c != nil {
		o.CacheTtlSeconds, o.CacheKeyFields = c.TtlSeconds, append([]string{}, c.KeyFields...)
	}
	return o
}

// PrimaryVerb records the main HTTP binding independently of the plugins.
// A client-streaming WebSocket upgrade does not make the operation read-only.
func PrimaryVerb(m *descriptorpb.MethodDescriptorProto) string {
	rule, _ := proto.GetExtension(m.GetOptions(), annotations.E_Http).(*annotations.HttpRule)
	verb, path := HTTPPattern(rule)
	if path == "" {
		return ""
	}
	return verb
}

// Policies projects service-wide effects as well as per-method annotations.
func (s *Service) Policies() map[string]Policy {
	out := make(map[string]Policy, len(s.Descriptor.GetMethod()))
	var cached bool
	for _, m := range s.Descriptor.GetMethod() {
		p := MethodPolicy(m)
		out[m.GetName()] = p
		cached = cached || p.CacheTtlSeconds > 0
	}
	if cached {
		for _, m := range s.Descriptor.GetMethod() {
			p, verb := out[m.GetName()], PrimaryVerb(m)
			p.InvalidatesCache = p.CacheTtlSeconds == 0 && verb != "GET" && verb != "HEAD"
			out[m.GetName()] = p
		}
	}
	return out
}

// Endpoint is an observed operation on a server or a client. All descriptor
// names are fully qualified (without the leading dot), except Method.
type Endpoint struct {
	Service, Method, Input, Output string
	ClientStream, ServerStream     bool
	Policy                         Policy
}

// HTTPPattern returns the declared verb and path for a single HTTP binding.
func HTTPPattern(r *annotations.HttpRule) (string, string) {
	switch p := r.GetPattern().(type) {
	case *annotations.HttpRule_Get:
		return "GET", p.Get
	case *annotations.HttpRule_Put:
		return "PUT", p.Put
	case *annotations.HttpRule_Post:
		return "POST", p.Post
	case *annotations.HttpRule_Patch:
		return "PATCH", p.Patch
	case *annotations.HttpRule_Delete:
		return "DELETE", p.Delete
	case *annotations.HttpRule_Custom:
		return p.Custom.GetKind(), p.Custom.GetPath()
	}
	return "", ""
}
