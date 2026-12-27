// Package sfopts reads sf.v1 and sf.arch.v2 extension options through generated Protobuf types.
package sfopts

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	kerrors "schema-first-demo/gen/go/errors"
	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	sfv1 "schema-first-demo/gen/go/sf/v1"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type ServiceOptions = sfv1.ServiceOptions
type ResourceSpec = sfv1.ResourceSpec
type MethodOptions = sfv1.MethodOptions
type AuthPolicy = sfv1.AuthPolicy
type RateLimitPolicy = sfv1.RateLimitPolicy
type CachePolicy = sfv1.CachePolicy
type FieldOptions = sfv1.FieldOptions
type ErrorOptions = sfv1.ErrorOptions

type CellOptions = sfarchv2.CellOptions
type PortOptions = sfarchv2.PortOptions
type FileArchOptions = sfarchv2.FileArchOptions
type TypeContractOptions = sfarchv2.TypeContractOptions
type FieldContractOptions = sfarchv2.FieldContractOptions
type ErrorContractOptions = sfarchv2.ErrorContractOptions
type ArchitectureManifest = sfarchv2.ArchitectureManifest
type TopologySpec = sfarchv2.TopologySpec
type ChannelSpec = sfarchv2.ChannelSpec
type DeploymentUnitSpec = sfarchv2.DeploymentUnitSpec
type EndpointRef = sfarchv2.EndpointRef
type PortDeclaration = sfarchv2.PortDeclaration
type BackpressureSpec = sfarchv2.BackpressureSpec
type StateSpec = sfarchv2.StateSpec
type ConcurrencySpec = sfarchv2.ConcurrencySpec
type SupervisionSpec = sfarchv2.SupervisionSpec
type CodegenBoundarySpec = sfarchv2.CodegenBoundarySpec
type DeploymentSpec = sfarchv2.DeploymentSpec
type PolicySpec = sfarchv2.PolicySpec

// Extension numbers are exposed for tests that assemble descriptor option messages.
var (
	ExtService       = protowire.Number(sfv1.E_Service.TypeDescriptor().Number())
	ExtMethod        = protowire.Number(sfv1.E_Method.TypeDescriptor().Number())
	ExtField         = protowire.Number(sfv1.E_Field.TypeDescriptor().Number())
	ExtError         = protowire.Number(sfv1.E_Error.TypeDescriptor().Number())
	ExtCell          = protowire.Number(sfarchv2.E_Cell.TypeDescriptor().Number())
	ExtPort          = protowire.Number(sfarchv2.E_Port.TypeDescriptor().Number())
	ExtFileArch      = protowire.Number(sfarchv2.E_FileArch.TypeDescriptor().Number())
	ExtTypeContract  = protowire.Number(sfarchv2.E_TypeContract.TypeDescriptor().Number())
	ExtFieldContract = protowire.Number(sfarchv2.E_FieldContract.TypeDescriptor().Number())
	ExtErrorContract = protowire.Number(sfarchv2.E_ErrorContract.TypeDescriptor().Number())
	ExtHTTPRule      = protowire.Number(annotations.E_Http.TypeDescriptor().Number())
)

type HTTPRule struct {
	Method string
	Path   string
	Body   string
}

func hasExtension(opts protoreflect.ProtoMessage, xt protoreflect.ExtensionType) bool {
	return opts != nil && opts.ProtoReflect().IsValid() && proto.HasExtension(opts, xt)
}

func GetServiceOptions(svc protoreflect.ServiceDescriptor) (*ServiceOptions, bool) {
	opts := svc.Options()
	if !hasExtension(opts, sfv1.E_Service) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfv1.E_Service).(*sfv1.ServiceOptions)
	return m, ok && m != nil
}

func GetMethodOptions(mtd protoreflect.MethodDescriptor) (*MethodOptions, bool) {
	opts := mtd.Options()
	if !hasExtension(opts, sfv1.E_Method) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfv1.E_Method).(*sfv1.MethodOptions)
	return m, ok && m != nil
}

func GetFieldOptions(fld protoreflect.FieldDescriptor) (*FieldOptions, bool) {
	opts := fld.Options()
	if !hasExtension(opts, sfv1.E_Field) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfv1.E_Field).(*sfv1.FieldOptions)
	return m, ok && m != nil
}

func GetErrorOptions(ev protoreflect.EnumValueDescriptor) (*ErrorOptions, bool) {
	opts := ev.Options()
	if !hasExtension(opts, sfv1.E_Error) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfv1.E_Error).(*sfv1.ErrorOptions)
	return m, ok && m != nil
}

func GetCellOptions(svc protoreflect.ServiceDescriptor) (*CellOptions, bool) {
	opts := svc.Options()
	if !hasExtension(opts, sfarchv2.E_Cell) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_Cell).(*sfarchv2.CellOptions)
	return m, ok && m != nil
}

func GetPortOptions(mtd protoreflect.MethodDescriptor) (*PortOptions, bool) {
	opts := mtd.Options()
	if !hasExtension(opts, sfarchv2.E_Port) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_Port).(*sfarchv2.PortOptions)
	return m, ok && m != nil
}

func GetFileArchOptions(file protoreflect.FileDescriptor) (*FileArchOptions, bool) {
	opts := file.Options()
	if !hasExtension(opts, sfarchv2.E_FileArch) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_FileArch).(*sfarchv2.FileArchOptions)
	return m, ok && m != nil
}

func GetTypeContractOptions(msg protoreflect.MessageDescriptor) (*TypeContractOptions, bool) {
	opts := msg.Options()
	if !hasExtension(opts, sfarchv2.E_TypeContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_TypeContract).(*sfarchv2.TypeContractOptions)
	return m, ok && m != nil
}

func GetFieldContractOptions(fld protoreflect.FieldDescriptor) (*FieldContractOptions, bool) {
	opts := fld.Options()
	if !hasExtension(opts, sfarchv2.E_FieldContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_FieldContract).(*sfarchv2.FieldContractOptions)
	return m, ok && m != nil
}

func GetErrorContractOptions(ev protoreflect.EnumValueDescriptor) (*ErrorContractOptions, bool) {
	opts := ev.Options()
	if !hasExtension(opts, sfarchv2.E_ErrorContract) {
		return nil, false
	}
	m, ok := proto.GetExtension(opts, sfarchv2.E_ErrorContract).(*sfarchv2.ErrorContractOptions)
	return m, ok && m != nil
}

// EffectiveFieldOptions reads v1 and v2 without mutating the shared descriptor.
// During migration an existing protection (PII, immutable) cannot be unset by
// adding a partially populated field_contract.
func EffectiveFieldOptions(fld protoreflect.FieldDescriptor) (*FieldOptions, bool) {
	old, ok := GetFieldOptions(fld)
	v, has := GetFieldContractOptions(fld)
	if !has {
		return old, ok
	}
	out := &FieldOptions{}
	if ok {
		out = proto.CloneOf(old)
	}
	out.Pii = out.Pii || v.Pii
	out.Filterable = out.Filterable || v.Filterable
	out.Sortable = out.Sortable || v.Sortable
	out.Immutable = out.Immutable || v.Immutable
	out.Unique = out.Unique || v.Unique
	out.Index = out.Index || v.Index
	out.Json = out.Json || v.Json
	if v.Column != "" {
		out.Column = v.Column
	}
	if v.SqlType != "" {
		out.SqlType = v.SqlType
	}
	out.Meta = overlay(out.Meta, v.Meta)
	return out, true
}

func overlay(dst, extra map[string]string) map[string]string {
	if len(extra) == 0 {
		return dst
	}
	if dst == nil {
		return maps.Clone(extra)
	}
	maps.Copy(dst, extra)
	return dst
}

func IsFieldPII(fld protoreflect.FieldDescriptor) bool {
	opts, _ := EffectiveFieldOptions(fld)
	return opts.GetPii()
}

// EffectiveErrorOptions projects fault metadata. The official Kratos status
// annotation always has priority (see EffectiveErrorStatus).
func EffectiveErrorOptions(ev protoreflect.EnumValueDescriptor) (*ErrorOptions, bool) {
	old, ok := GetErrorOptions(ev)
	v, has := GetErrorContractOptions(ev)
	if !has {
		return old, ok
	}
	out := &ErrorOptions{}
	if ok {
		out = proto.CloneOf(old)
	}
	if v.Message != "" {
		out.Message = v.Message
	}
	if v.I18NKey != "" {
		out.I18NKey = v.I18NKey
	}
	if v.StatusCode != 0 {
		out.HttpStatus = v.StatusCode
	}
	out.Retryable = out.Retryable || v.Retryable
	return out, true
}

// EffectiveMethodOptions also preserves events and custom template metadata
// on ports which intentionally carry no policy.
func EffectiveMethodOptions(mtd protoreflect.MethodDescriptor) (*MethodOptions, bool) {
	old, ok := GetMethodOptions(mtd)
	po, has := GetPortOptions(mtd)
	if !has || (po.Policy == nil && len(po.EmitsEvents) == 0 && len(po.Meta) == 0) {
		return old, ok
	}
	out := &MethodOptions{}
	if ok {
		out = proto.CloneOf(old)
	}
	for _, event := range po.EmitsEvents {
		if !slices.Contains(out.EmitsEvents, event) {
			out.EmitsEvents = append(out.EmitsEvents, event)
		}
	}
	out.Meta = overlay(out.Meta, po.Meta)
	p := po.Policy
	if p == nil {
		return out, true
	}
	out.Idempotent = out.Idempotent || p.Idempotent
	out.AuditLog = out.AuditLog || p.AuditLog
	if p.TimeoutMs != 0 {
		out.TimeoutMs = p.TimeoutMs
	}
	if p.Transaction != "" {
		out.Transaction = p.Transaction
	}
	if p.Auth != nil {
		out.Auth = &AuthPolicy{
			Public: p.Auth.Public, ScopeField: p.Auth.ScopeField,
			Permissions: slices.Clone(p.Auth.Permissions), Roles: slices.Clone(p.Auth.Roles),
		}
	}
	if p.RateLimit != nil {
		out.RateLimit = &RateLimitPolicy{RequestsPerMinute: p.RateLimit.RequestsPerMinute, Scope: p.RateLimit.Scope}
	}
	if p.Cache != nil {
		out.Cache = &CachePolicy{TtlSeconds: p.Cache.TtlSeconds, KeyFields: slices.Clone(p.Cache.KeyFields)}
	}
	return out, true
}

// CachesResponses is evaluated once per service. A service with cached
// reads must also observe unannotated operations that can change the data.
func CachesResponses(svc protoreflect.ServiceDescriptor) bool {
	methods := svc.Methods()
	for i := range methods.Len() {
		opts, _ := EffectiveMethodOptions(methods.Get(i))
		if opts.GetCache().GetTtlSeconds() > 0 {
			return true
		}
	}
	return false
}

// InvalidatesCache treats uncached RPCs without an explicit read-only HTTP
// binding as potential writes. Cache epochs are scoped to one service.
func InvalidatesCache(hasCache bool, md protoreflect.MethodDescriptor, opts *MethodOptions) bool {
	if !hasCache || opts.GetCache().GetTtlSeconds() > 0 {
		return false
	}
	rule, ok := GetHTTPRule(md)
	return !ok || (rule.Method != "GET" && rule.Method != "HEAD")
}

// ValidateMethodPolicy checks declared policies before projection to a target.
func ValidateMethodPolicy(md protoreflect.MethodDescriptor) error {
	if port, ok := GetPortOptions(md); ok && port.Policy != nil {
		if err := validateWorkflowPolicy(md, port.Policy); err != nil {
			return err
		}
	}
	effective, _ := EffectiveMethodOptions(md)
	cache := effective.GetCache()
	if cache.GetTtlSeconds() > 0 {
		if effective.GetIdempotent() {
			return fmt.Errorf("%s: cache and idempotency cannot apply to the same RPC", md.FullName())
		}
		for _, name := range cache.GetKeyFields() {
			f := md.Input().Fields().ByName(protoreflect.Name(name))
			if f == nil || f.IsList() || f.IsMap() || f.Message() != nil {
				return fmt.Errorf("%s: cache key %q must name a scalar request field", md.FullName(), name)
			}
		}
	}
	if (md.IsStreamingServer() || md.IsStreamingClient()) && (cache.GetTtlSeconds() > 0 || effective.GetIdempotent()) {
		return fmt.Errorf("%s: response caching and idempotency require a unary RPC", md.FullName())
	}
	if limit := effective.GetRateLimit(); limit.GetRequestsPerMinute() > 0 {
		switch limit.GetScope() {
		case "", "global", "user", "ip":
		default:
			return fmt.Errorf("%s: unknown rate limit scope %q", md.FullName(), limit.GetScope())
		}
	}
	auth := effective.GetAuth()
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
	if old, ok := GetMethodOptions(md); ok && old.Auth != nil && !proto.Equal(old.Auth, auth) {
		return fmt.Errorf("%s: conflicting sf.v1.method and sf.arch.v2.port auth policies", md.FullName())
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

// EffectiveErrorStatus prefers the official Kratos annotation and falls back to
// the deprecated (sf.v1.error).http_status for existing schemas.
func EffectiveErrorStatus(enum protoreflect.EnumDescriptor, ev protoreflect.EnumValueDescriptor) (uint32, bool) {
	if code, ok := OfficialErrorStatus(enum, ev); ok {
		return code, true
	}
	if eo, ok := EffectiveErrorOptions(ev); ok && eo.HttpStatus > 0 {
		return eo.HttpStatus, true
	}
	return 0, false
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
