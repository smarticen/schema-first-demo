// Package sfopts reads sf.v1 extension options through generated Protobuf types.
package sfopts

import (
	kerrors "schema-first-demo/internal/sfopts/kratoserrors"
	sfv1 "schema-first-demo/internal/sfopts/sfv1"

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

// Extension numbers are exposed for tests that assemble descriptor option messages.
var (
	ExtService  = protowire.Number(sfv1.E_Service.TypeDescriptor().Number())
	ExtMethod   = protowire.Number(sfv1.E_Method.TypeDescriptor().Number())
	ExtField    = protowire.Number(sfv1.E_Field.TypeDescriptor().Number())
	ExtError    = protowire.Number(sfv1.E_Error.TypeDescriptor().Number())
	ExtHTTPRule = protowire.Number(annotations.E_Http.TypeDescriptor().Number())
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
	if eo, ok := GetErrorOptions(ev); ok && eo.HttpStatus > 0 {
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
