// Package meta decodes meta.v1 custom Protobuf options directly from wire bytes
// so platform plugins and the sf CLI have zero bootstrap dependency on generated code.
package meta

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	ExtService = protowire.Number(50001)
	ExtMethod  = protowire.Number(50002)
	ExtField   = protowire.Number(50003)
	ExtError   = protowire.Number(50004)
)

type SloSpec struct {
	P99MS        uint32
	Availability string
}

type ServiceMeta struct {
	Internal       bool
	Domain         string
	Owner          string
	Summary        string
	DependsOn      []string
	DeploymentUnit string
	SLO            *SloSpec
}

type AuthPolicy struct {
	Public      bool
	Permissions []string
}

type CachePolicy struct {
	TTLSeconds uint32
	KeyFields  []string
}

type RateLimitPolicy struct {
	RequestsPerMinute uint32
	Scope             string
}

type MethodMeta struct {
	Auth        *AuthPolicy
	Cache       *CachePolicy
	RateLimit   *RateLimitPolicy
	Idempotent  bool
	AuditLog    bool
	EmitsEvents []string
	AIHint      string
	Transaction uint64
}

type FieldMeta struct {
	PII   bool
	DBRef string
}

type ErrorMeta struct {
	HTTPStatus     uint32
	ConnectCode    string
	Retryable      bool
	DefaultMessage string
	I18nKey        string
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

func GetServiceMeta(svc protoreflect.ServiceDescriptor) (*ServiceMeta, bool) {
	raw, ok := extractExtBytes(svc.Options(), ExtService)
	if !ok {
		return nil, false
	}
	m := &ServiceMeta{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.Domain = asString(val)
		case 2:
			m.Owner = asString(val)
		case 3:
			m.Summary = asString(val)
		case 4:
			m.DependsOn = append(m.DependsOn, asString(val))
		case 5:
			m.DeploymentUnit = asString(val)
		case 6:
			slo := &SloSpec{}
			walkFields(asBytes(val), func(snum protowire.Number, _ protowire.Type, sval []byte) {
				switch snum {
				case 1:
					slo.P99MS = uint32(asVarint(sval))
				case 2:
					slo.Availability = asString(sval)
				}
			})
			m.SLO = slo
		case 7:
			m.Internal = asVarint(val) != 0
		}
	})
	if m.DeploymentUnit == "" {
		m.DeploymentUnit = "monolith"
	}
	return m, true
}

func GetMethodMeta(mtd protoreflect.MethodDescriptor) (*MethodMeta, bool) {
	raw, ok := extractExtBytes(mtd.Options(), ExtMethod)
	if !ok {
		return nil, false
	}
	m := &MethodMeta{}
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
				}
			})
			m.Auth = auth
		case 2:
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
		case 3:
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
		case 4:
			m.Idempotent = asVarint(val) != 0
		case 5:
			m.AuditLog = asVarint(val) != 0
		case 6:
			m.EmitsEvents = append(m.EmitsEvents, asString(val))
		case 7:
			m.AIHint = asString(val)
		case 8:
			m.Transaction = asVarint(val)
		}
	})
	return m, true
}

func GetFieldMeta(fld protoreflect.FieldDescriptor) (*FieldMeta, bool) {
	raw, ok := extractExtBytes(fld.Options(), ExtField)
	if !ok {
		return nil, false
	}
	m := &FieldMeta{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.PII = asVarint(val) != 0
		case 2:
			m.DBRef = asString(val)
		}
	})
	return m, true
}

func GetErrorMeta(ev protoreflect.EnumValueDescriptor) (*ErrorMeta, bool) {
	raw, ok := extractExtBytes(ev.Options(), ExtError)
	if !ok {
		return nil, false
	}
	m := &ErrorMeta{}
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 1:
			m.HTTPStatus = uint32(asVarint(val))
		case 2:
			m.ConnectCode = asString(val)
		case 3:
			m.Retryable = asVarint(val) != 0
		case 4:
			m.DefaultMessage = asString(val)
		case 5:
			m.I18nKey = asString(val)
		}
	})
	return m, true
}

// GetHTTPRule decodes google.api.http (extension 72295728) from a MethodDescriptor.
func GetHTTPRule(mtd protoreflect.MethodDescriptor) (*HTTPRule, bool) {
	raw, ok := extractExtBytes(mtd.Options(), 72295728)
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

// HasValidateRule inspects whether buf.validate.field (1159) is attached.
func HasValidateRule(fld protoreflect.FieldDescriptor) string {
	raw, ok := extractExtBytes(fld.Options(), 1159)
	if !ok {
		return ""
	}
	var hints []string
	walkFields(raw, func(num protowire.Number, _ protowire.Type, val []byte) {
		switch num {
		case 25:
			hints = append(hints, "required")
		case 1:
			hints = append(hints, "float")
		case 2:
			hints = append(hints, "double")
		case 3:
			hints = append(hints, "int32")
		case 4:
			hints = append(hints, "int64")
		case 5:
			hints = append(hints, "uint32")
		case 14:
			walkFields(asBytes(val), func(snum protowire.Number, _ protowire.Type, sval []byte) {
				switch snum {
				case 2:
					hints = append(hints, fmt.Sprintf("min_len=%d", asVarint(sval)))
				case 3:
					hints = append(hints, fmt.Sprintf("max_len=%d", asVarint(sval)))
				case 10:
					hints = append(hints, fmt.Sprintf("in=%q", asString(sval)))
				case 12:
					if asVarint(sval) != 0 {
						hints = append(hints, "email")
					}
				case 19:
					hints = append(hints, fmt.Sprintf("len=%d", asVarint(sval)))
				case 23:
					if asVarint(sval) != 0 {
						hints = append(hints, "uuid")
					}
				}
			})
			if len(hints) == 0 {
				hints = append(hints, "string_rule")
			}
		case 18:
			hints = append(hints, "repeated_rule")
		}
	})
	return strings.Join(hints, ", ")
}

func CleanComment(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

func ToPascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || r == ':' || r == '/'
	})
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			b.WriteString(strings.ToLower(p[1:]))
		}
	}
	return b.String()
}

func TrimEnumPrefix(enumName, valName string) string {
	prefix := strings.ToUpper(camelToSnake(enumName)) + "_"
	if strings.HasPrefix(valName, prefix) {
		return strings.TrimPrefix(valName, prefix)
	}
	return valName
}

func camelToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func ShortEventName(full string) string {
	if idx := strings.LastIndex(full, "."); idx >= 0 {
		return full[idx+1:]
	}
	return full
}
