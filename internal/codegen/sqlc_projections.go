package codegen

import (
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const sqlcPreset = "sqlc-adapters"

// PublicRPC is a descriptor-backed lookup for application templates. A bare
// method name is accepted only when unique among generated public services.
type PublicRPC struct {
	Service *ServiceModel
	Method  *MethodModel
}

func (m *ProjectModel) PublicRPC(name string) (PublicRPC, error) {
	var found PublicRPC
	for _, svc := range m.PublicServices() {
		for _, method := range svc.Methods {
			if name != method.ProtoName && name != svc.FullName+"."+method.ProtoName {
				continue
			}
			if found.Method != nil {
				return PublicRPC{}, fmt.Errorf("ambiguous RPC %q, use the fully qualified name", name)
			}
			found = PublicRPC{svc, method}
		}
	}
	if found.Method == nil {
		return PublicRPC{}, fmt.Errorf("unknown public RPC %q", name)
	}
	return found, nil
}

type ListProjection struct {
	Slug, Message, Row string
	Fields             []ProjectionField
}

type ProjectionField struct {
	Target, Source, Cast string
}

func messageField(msg *protogen.Message, name string) *protogen.Field {
	for _, field := range msg.Fields {
		if string(field.Desc.Name()) == name {
			return field
		}
	}
	return nil
}

// ListProjection checks the selected columns against the generated sqlc
// signature and the plain Go contract, never against a guessed table name.
// Adding a column or response field cannot silently widen the projection.
func (m *ProjectModel) ListProjection(query, rpc, field string, fields map[string]any) (ListProjection, error) {
	var result ListProjection
	q, err := m.Query(query)
	if err != nil {
		return result, err
	}
	row, list := strings.CutPrefix(q.ResultType, "[]")
	if !list || !token.IsExported(row) || !token.IsIdentifier(row) || len(q.ResultFields) == 0 {
		return result, fmt.Errorf("expected sqlc :many struct result, got %q", q.ResultType)
	}
	target, err := m.PublicRPC(rpc)
	if err != nil {
		return result, err
	}
	method := target.Method
	if method.ServerStream || method.ClientStream || (target.Service.IsCRUD && method.CRUDRole != "") {
		return result, fmt.Errorf("%s requires a unary RPC with an application contract", rpc)
	}
	items := messageField(method.Output, field)
	if items == nil || !items.Desc.IsList() || items.Message == nil {
		return result, fmt.Errorf("%s.%s must be a repeated response message", method.Output.Desc.FullName(), field)
	}
	if len(fields) == 0 {
		return result, fmt.Errorf("%s.%s requires a nonempty fields map", rpc, field)
	}
	group, err := m.contractsFor(target.Service)
	if err != nil {
		return result, err
	}
	result = ListProjection{Slug: target.Service.Slug, Message: group.names[items.Message.Desc.FullName()].GoName, Row: row}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		f := messageField(items.Message, name)
		if f == nil || f.Desc.IsList() || f.Desc.IsMap() || f.Desc.HasPresence() || f.Enum != nil || f.Desc.Kind() == protoreflect.BytesKind {
			return result, fmt.Errorf("%s.%s must be a plain scalar contract field", items.Message.Desc.FullName(), name)
		}
		p := ProjectionField{Target: f.GoName}
		switch v := fields[name].(type) {
		case string:
			p.Source = v
		case map[string]any:
			p.Source, _ = v["from"].(string)
			p.Cast, _ = v["cast"].(string)
			if len(v) != 2 || p.Cast != "int32" {
				return result, fmt.Errorf("%s: expected {from: Column, cast: int32}", name)
			}
		}
		source := q.ResultFields[p.Source]
		dest := scalarGoType(f.Desc.Kind())
		if source == "" || !token.IsExported(p.Source) {
			return result, fmt.Errorf("%s: unknown sqlc column %q on %s", name, p.Source, row)
		}
		if (p.Cast == "" && source != dest) || (p.Cast != "" && (source != "int64" || dest != "int32")) {
			return result, fmt.Errorf("%s.%s (%s) cannot populate %s.%s (%s) with cast %q", row, p.Source, source, result.Message, name, dest, p.Cast)
		}
		result.Fields = append(result.Fields, p)
	}
	return result, nil
}

// ListProjections groups by contract package for deterministic imports.
func (m *ProjectModel) ListProjections(data map[string]any) (map[string]map[string]ListProjection, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("expected at least one sqlc projection")
	}
	groups := map[string]map[string]ListProjection{}
	for _, query := range slices.Sorted(maps.Keys(data)) {
		spec, _ := data[query].(map[string]any)
		rpc, _ := spec["rpc"].(string)
		field, _ := spec["field"].(string)
		fields, _ := spec["fields"].(map[string]any)
		if len(spec) != 3 || rpc == "" || field == "" || fields == nil {
			return nil, fmt.Errorf("%s: expected rpc, field and fields", query)
		}
		p, err := m.ListProjection(query, rpc, field, fields)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", query, err)
		}
		if groups[p.Slug] == nil {
			groups[p.Slug] = map[string]ListProjection{}
		}
		groups[p.Slug][query] = p
	}
	return groups, nil
}
