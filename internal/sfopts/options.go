// Package sfopts decodes sf.v1 custom Protobuf options directly from wire bytes
// so protoc plugins and codegen have zero bootstrap dependency on generated Go option packages.
package sfopts

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	ExtService  = protowire.Number(50001)
	ExtMethod   = protowire.Number(50002)
	ExtField    = protowire.Number(50003)
	ExtError    = protowire.Number(50004)
	ExtHTTPRule = protowire.Number(72295728)
)

type ServiceOptions struct {
	Domain         string
	Owner          string
	Summary        string
	Resource       *ResourceSpec
	DependsOn      []string
	DeploymentUnit string
	Internal       bool
	ConsumesEvents []string
	Meta           map[string]string
}

type ResourceSpec struct {
	Name         string
	Table        string
	SoftDelete   bool
	GenerateCRUD bool
	ScopeField   string
	VersionField string
}

type MethodOptions struct {
	Auth        *AuthPolicy
	RateLimit   *RateLimitPolicy
	Cache       *CachePolicy
	Idempotent  bool
	AuditLog    bool
	TimeoutMS   uint32
	Transaction string
	EmitsEvents []string
	Meta        map[string]string
}

type AuthPolicy struct {
	Public      bool
	Permissions []string
	Roles       []string
	ScopeField  string
}

type RateLimitPolicy struct {
	RequestsPerMinute uint32
	Scope             string
}

type CachePolicy struct {
	TTLSeconds uint32
	KeyFields  []string
}

type FieldOptions struct {
	PII        bool
	Filterable bool
	Sortable   bool
	Immutable  bool
	Column     string
	SQLType    string
	Unique     bool
	Index      bool
	JSON       bool
	Meta       map[string]string
}

type ErrorOptions struct {
	HTTPStatus uint32
	Message    string
	Retryable  bool
	I18nKey    string
}

type HTTPRule struct {
	Method string
	Path   string
	Body   string
}

func extractExtBytes(opts protoreflect.ProtoMessage, extNum protowire.Number) ([]byte, bool) {
	if opts == nil || !opts.ProtoReflect().IsValid() {
		return nil, false
	}
	b, err := proto.Marshal(opts)
	if err != nil {
		return nil, false
	}
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, false
		}
		b = b[n:]
		if num == extNum && typ == protowire.BytesType {
			v, vn := protowire.ConsumeBytes(b)
			if vn < 0 {
				return nil, false
			}
			return v, true
		}
		vn := protowire.ConsumeFieldValue(num, typ, b)
		if vn < 0 {
			return nil, false
		}
		b = b[vn:]
	}
	return nil, false
}

func walkFields(b []byte, fn func(num protowire.Number, typ protowire.Type, val []byte)) {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return
		}
		b = b[n:]
		vn := protowire.ConsumeFieldValue(num, typ, b)
		if vn < 0 {
			return
		}
		fn(num, typ, b[:vn])
		b = b[vn:]
	}
}

func asString(val []byte) string {
	s, n := protowire.ConsumeString(val)
	if n < 0 {
		return ""
	}
	return s
}

func asBytes(val []byte) []byte {
	v, n := protowire.ConsumeBytes(val)
	if n < 0 {
		return nil
	}
	return v
}

func asVarint(val []byte) uint64 {
	v, n := protowire.ConsumeVarint(val)
	if n < 0 {
		return 0
	}
	return v
}

func decodeMapEntry(raw []byte) (string, string) {
	var k, v string
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			k = asString(val)
		case 2:
			v = asString(val)
		}
	})
	return k, v
}

func appendMeta(dst *map[string]string, val []byte) {
	k, v := decodeMapEntry(asBytes(val))
	if k == "" {
		return
	}
	if *dst == nil {
		*dst = map[string]string{}
	}
	(*dst)[k] = v
}

func GetServiceOptions(svc protoreflect.ServiceDescriptor) (*ServiceOptions, bool) {
	raw, ok := extractExtBytes(svc.Options(), ExtService)
	if !ok {
		return nil, false
	}
	m := &ServiceOptions{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.Domain = asString(val)
		case 2:
			m.Owner = asString(val)
		case 3:
			m.Summary = asString(val)
		case 4:
			res := &ResourceSpec{}
			walkFields(asBytes(val), func(rnum protowire.Number, _ protowire.Type, rval []byte) {
				switch rnum {
				case 1:
					res.Name = asString(rval)
				case 2:
					res.Table = asString(rval)
				case 3:
					res.SoftDelete = asVarint(rval) != 0
				case 4:
					res.GenerateCRUD = asVarint(rval) != 0
				case 5:
					res.ScopeField = asString(rval)
				case 6:
					res.VersionField = asString(rval)
				}
			})
			m.Resource = res
		case 5:
			m.DependsOn = append(m.DependsOn, asString(val))
		case 6:
			m.DeploymentUnit = asString(val)
		case 7:
			m.Internal = asVarint(val) != 0
		case 8:
			m.ConsumesEvents = append(m.ConsumesEvents, asString(val))
		case 9:
			appendMeta(&m.Meta, val)
		}
	})
	return m, true
}

func GetMethodOptions(mtd protoreflect.MethodDescriptor) (*MethodOptions, bool) {
	raw, ok := extractExtBytes(mtd.Options(), ExtMethod)
	if !ok {
		return nil, false
	}
	m := &MethodOptions{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			auth := &AuthPolicy{}
			walkFields(asBytes(val), func(anum protowire.Number, _ protowire.Type, aval []byte) {
				switch anum {
				case 1:
					auth.Public = asVarint(aval) != 0
				case 2:
					auth.Permissions = append(auth.Permissions, asString(aval))
				case 3:
					auth.Roles = append(auth.Roles, asString(aval))
				case 4:
					auth.ScopeField = asString(aval)
				}
			})
			m.Auth = auth
		case 2:
			rl := &RateLimitPolicy{}
			walkFields(asBytes(val), func(rnum protowire.Number, _ protowire.Type, rval []byte) {
				switch rnum {
				case 1:
					rl.RequestsPerMinute = uint32(asVarint(rval))
				case 2:
					rl.Scope = asString(rval)
				}
			})
			m.RateLimit = rl
		case 3:
			cache := &CachePolicy{}
			walkFields(asBytes(val), func(cnum protowire.Number, _ protowire.Type, cval []byte) {
				switch cnum {
				case 1:
					cache.TTLSeconds = uint32(asVarint(cval))
				case 2:
					cache.KeyFields = append(cache.KeyFields, asString(cval))
				}
			})
			m.Cache = cache
		case 4:
			m.Idempotent = asVarint(val) != 0
		case 5:
			m.AuditLog = asVarint(val) != 0
		case 6:
			m.TimeoutMS = uint32(asVarint(val))
		case 7:
			m.Transaction = asString(val)
		case 8:
			m.EmitsEvents = append(m.EmitsEvents, asString(val))
		case 9:
			appendMeta(&m.Meta, val)
		}
	})
	return m, true
}

func GetFieldOptions(fld protoreflect.FieldDescriptor) (*FieldOptions, bool) {
	raw, ok := extractExtBytes(fld.Options(), ExtField)
	if !ok {
		return nil, false
	}
	m := &FieldOptions{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.PII = asVarint(val) != 0
		case 2:
			m.Filterable = asVarint(val) != 0
		case 3:
			m.Sortable = asVarint(val) != 0
		case 4:
			m.Immutable = asVarint(val) != 0
		case 5:
			m.Column = asString(val)
		case 6:
			m.SQLType = asString(val)
		case 7:
			m.Unique = asVarint(val) != 0
		case 8:
			m.Index = asVarint(val) != 0
		case 9:
			m.JSON = asVarint(val) != 0
		case 10:
			appendMeta(&m.Meta, val)
		}
	})
	return m, true
}

func GetErrorOptions(ev protoreflect.EnumValueDescriptor) (*ErrorOptions, bool) {
	raw, ok := extractExtBytes(ev.Options(), ExtError)
	if !ok {
		return nil, false
	}
	m := &ErrorOptions{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.HTTPStatus = uint32(asVarint(val))
		case 2:
			m.Message = asString(val)
		case 3:
			m.Retryable = asVarint(val) != 0
		case 4:
			m.I18nKey = asString(val)
		}
	})
	return m, true
}

func GetHTTPRule(mtd protoreflect.MethodDescriptor) (*HTTPRule, bool) {
	raw, ok := extractExtBytes(mtd.Options(), ExtHTTPRule)
	if !ok {
		return nil, false
	}
	r := &HTTPRule{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 2:
			r.Method, r.Path = "GET", asString(val)
		case 3:
			r.Method, r.Path = "PUT", asString(val)
		case 4:
			r.Method, r.Path = "POST", asString(val)
		case 5:
			r.Method, r.Path = "DELETE", asString(val)
		case 6:
			r.Method, r.Path = "PATCH", asString(val)
		case 7:
			r.Body = asString(val)
		}
	})
	if r.Path == "" {
		return nil, false
	}
	return r, true
}
