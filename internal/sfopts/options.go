// Package sfopts reads sf.arch.v2 extension options through generated Protobuf types.
package sfopts

import (
	"fmt"
	"strings"

	kerrors "schema-first-demo/gen/go/errors"
	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type HTTPRule struct {
	Method string
	Path   string
	Body   string
}

func hasExtension(opts protoreflect.ProtoMessage, xt protoreflect.ExtensionType) bool {
	return opts != nil && opts.ProtoReflect().IsValid() && proto.HasExtension(opts, xt)
}

func GetCellOptions(svc protoreflect.ServiceDescriptor) (*sfarchv2.CellOptions, bool) {
	opts := svc.Options()
	if !hasExtension(opts, sfarchv2.E_Cell) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_Cell).(*sfarchv2.CellOptions)
	return m, ok && m != nil
}

func GetPortOptions(mtd protoreflect.MethodDescriptor) (*sfarchv2.PortOptions, bool) {
	opts := mtd.Options()
	if !hasExtension(opts, sfarchv2.E_Port) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_Port).(*sfarchv2.PortOptions)
	return m, ok && m != nil
}

func GetFileArchOptions(file protoreflect.FileDescriptor) (*sfarchv2.FileArchOptions, bool) {
	opts := file.Options()
	if !hasExtension(opts, sfarchv2.E_FileArch) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_FileArch).(*sfarchv2.FileArchOptions)
	return m, ok && m != nil
}

func GetTypeContractOptions(msg protoreflect.MessageDescriptor) (*sfarchv2.TypeContractOptions, bool) {
	opts := msg.Options()
	if !hasExtension(opts, sfarchv2.E_TypeContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_TypeContract).(*sfarchv2.TypeContractOptions)
	return m, ok && m != nil
}

func GetFieldContractOptions(fld protoreflect.FieldDescriptor) (*sfarchv2.FieldContractOptions, bool) {
	opts := fld.Options()
	if !hasExtension(opts, sfarchv2.E_FieldContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_FieldContract).(*sfarchv2.FieldContractOptions)
	return m, ok && m != nil
}

func GetErrorContractOptions(ev protoreflect.EnumValueDescriptor) (*sfarchv2.ErrorContractOptions, bool) {
	opts := ev.Options()
	if !hasExtension(opts, sfarchv2.E_ErrorContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_ErrorContract).(*sfarchv2.ErrorContractOptions)
	return m, ok && m != nil
}

func IsFieldPII(fld protoreflect.FieldDescriptor) bool {
	opts, _ := GetFieldContractOptions(fld)
	return opts.GetPii()
}

// CachesResponses is evaluated once per service. A service with cached
// reads must also observe unannotated operations that can change the data.
func CachesResponses(svc protoreflect.ServiceDescriptor) bool {
	methods := svc.Methods()
	for i := range methods.Len() {
		port, _ := GetPortOptions(methods.Get(i))
		if port.GetPolicy().GetCache().GetTtlSeconds() > 0 {
			return true
		}
	}
	return false
}

// InvalidatesCache treats uncached RPCs without an explicit read-only HTTP
// binding as potential writes. Cache epochs are scoped to one service.
func InvalidatesCache(hasCache bool, md protoreflect.MethodDescriptor, policy *sfarchv2.PolicySpec) bool {
	if !hasCache || policy.GetCache().GetTtlSeconds() > 0 {
		return false
	}
	rule, ok := GetHTTPRule(md)
	return !ok || (rule.Method != "GET" && rule.Method != "HEAD")
}

// ValidateMethodPolicy checks declared policies before projection to a target.
func ValidateMethodPolicy(md protoreflect.MethodDescriptor) error {
	port, _ := GetPortOptions(md)
	policy := port.GetPolicy()
	if policy == nil {
		return nil
	}
	if err := validateWorkflowPolicy(md, policy); err != nil {
		return err
	}
	cache := policy.GetCache()
	if cache.GetTtlSeconds() > 0 {
		if policy.GetIdempotent() {
			return fmt.Errorf("%s: cache and idempotency cannot apply to the same RPC", md.FullName())
		}
		for _, name := range cache.GetKeyFields() {
			f := md.Input().Fields().ByName(protoreflect.Name(name))
			if f == nil || f.IsList() || f.IsMap() || f.Message() != nil {
				return fmt.Errorf("%s: cache key %q must name a scalar request field", md.FullName(), name)
			}
		}
	}
	if (md.IsStreamingServer() || md.IsStreamingClient()) && (cache.GetTtlSeconds() > 0 || policy.GetIdempotent()) {
		return fmt.Errorf("%s: response caching and idempotency require a unary RPC", md.FullName())
	}
	if limit := policy.GetRateLimit(); limit.GetRequestsPerMinute() > 0 {
		switch limit.GetScope() {
		case "", "global", "user", "ip":
		default:
			return fmt.Errorf("%s: unknown rate limit scope %q", md.FullName(), limit.GetScope())
		}
	}
	auth := policy.GetAuth()
	if auth == nil {
		return nil
	}
	for _, names := range [][]string{auth.Permissions, auth.Roles} {
		for _, name := range names {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("%s: blank permission or role in auth policy", md.FullName())
			}
		}
	}
	if auth.ScopeField != "" {
		if md.IsStreamingClient() {
			return fmt.Errorf("%s: scope_field requires a request at stream setup", md.FullName())
		}
		msg := md.Input()
		parts := strings.Split(auth.ScopeField, ".")
		for i, name := range parts {
			if msg == nil {
				return fmt.Errorf("%s: unknown scope_field %q", md.FullName(), auth.ScopeField)
			}
			f := msg.Fields().ByName(protoreflect.Name(name))
			if f == nil || f.IsList() || f.IsMap() || (i == len(parts)-1 && f.Message() != nil) {
				return fmt.Errorf("%s: scope_field %q must resolve to a scalar request field", md.FullName(), auth.ScopeField)
			}
			// Both backends authorize using the same text identifier. Floating
			// point and bytes have no canonical string form across Go and JS.
			switch f.Kind() {
			case protoreflect.FloatKind, protoreflect.DoubleKind, protoreflect.BytesKind:
				return fmt.Errorf("%s: scope_field %q must be a string, integer, enum or bool", md.FullName(), auth.ScopeField)
			}
			msg = f.Message()
		}
	}
	if auth.Public && (len(auth.Permissions) != 0 || len(auth.Roles) != 0 || auth.ScopeField != "") {
		return fmt.Errorf("%s: public RPC cannot require permissions, roles or a scope", md.FullName())
	}
	return nil
}

// Retry and compensation describe workflow intent. Neither implies an
// automatic retry or call to another RPC in generated middleware.
func validateWorkflowPolicy(md protoreflect.MethodDescriptor, policy *sfarchv2.PolicySpec) error {
	if r := policy.Retry; r != nil {
		if r.MaxAttempts == 0 {
			return fmt.Errorf("%s: retry.max_attempts must be positive", md.FullName())
		}
		if r.MaxBackoffMs != 0 && r.InitialBackoffMs > r.MaxBackoffMs {
			return fmt.Errorf("%s: retry.initial_backoff_ms exceeds max_backoff_ms", md.FullName())
		}
	}
	ref := policy.CompensationMethod
	if ref == "" {
		return nil
	}
	// Resolve the RPC descriptor, never a port alias or another service's method.
	svc := md.Parent().(protoreflect.ServiceDescriptor)
	full := protoreflect.FullName(strings.TrimPrefix(ref, "."))
	target := svc.Methods().ByName(full.Name())
	if target == nil || (ref != string(target.Name()) && full != target.FullName()) {
		return fmt.Errorf("%s: compensation_method %q must name an RPC in %s", md.FullName(), ref, svc.FullName())
	}
	if target.FullName() == md.FullName() {
		return fmt.Errorf("%s: compensation_method cannot reference the RPC itself", md.FullName())
	}
	return nil
}

func extensionInt32(opts protoreflect.ProtoMessage, xt protoreflect.ExtensionType) (int32, bool) {
	if !hasExtension(opts, xt) {
		return 0, false
	}
	switch v := proto.GetExtension(opts, xt).(type) {
	case int32:
		return v, true
	case *int32:
		if v != nil {
			return *v, true
		}
	}
	return 0, false
}

// OfficialErrorStatus reads (errors.code) or (errors.default_code) from the
// Kratos protoc-gen-go-errors annotations.
func OfficialErrorStatus(enum protoreflect.EnumDescriptor, ev protoreflect.EnumValueDescriptor) (uint32, bool) {
	if code, ok := extensionInt32(ev.Options(), kerrors.E_Code); ok && code > 0 {
		return uint32(code), true
	}
	if code, ok := extensionInt32(enum.Options(), kerrors.E_DefaultCode); ok && code > 0 {
		return uint32(code), true
	}
	return 0, false
}

// EffectiveErrorStatus gives Kratos precedence over an explicit contract status.
func EffectiveErrorStatus(enum protoreflect.EnumDescriptor, ev protoreflect.EnumValueDescriptor) (uint32, bool) {
	if code, ok := OfficialErrorStatus(enum, ev); ok {
		return code, true
	}
	contract, _ := GetErrorContractOptions(ev)
	status := contract.GetStatusCode()
	return status, status != 0
}

func GetHTTPRule(mtd protoreflect.MethodDescriptor) (*HTTPRule, bool) {
	opts := mtd.Options()
	if !hasExtension(opts, annotations.E_Http) {
		return nil, false
	}
	rule, ok := proto.GetExtension(opts, annotations.E_Http).(*annotations.HttpRule)
	if !ok || rule == nil {
		return nil, false
	}
	out := &HTTPRule{Body: rule.GetBody()}
	switch pattern := rule.Pattern.(type) {
	case *annotations.HttpRule_Get:
		out.Method, out.Path = "GET", pattern.Get
	case *annotations.HttpRule_Put:
		out.Method, out.Path = "PUT", pattern.Put
	case *annotations.HttpRule_Post:
		out.Method, out.Path = "POST", pattern.Post
	case *annotations.HttpRule_Delete:
		out.Method, out.Path = "DELETE", pattern.Delete
	case *annotations.HttpRule_Patch:
		out.Method, out.Path = "PATCH", pattern.Patch
	case *annotations.HttpRule_Custom:
		out.Method, out.Path = pattern.Custom.GetKind(), pattern.Custom.GetPath()
	}
	if out.Path == "" {
		return nil, false
	}
	return out, true
}
