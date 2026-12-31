package codegen

import (
	"fmt"
	"regexp"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/gofeaturespb"
)

type readClient struct {
	Packages []RequestPackageModel
	Tools    []readTool
}

type readTool struct {
	Method                      *MethodModel
	Name, Procedure, Permission string
	Scope                       *protogen.Field
	Schema                      map[string]any
}

var mcpToolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// MCPReadClient is intentionally stricter than the metadata-only MCP catalog.
// An HTTP verb or a tool label alone cannot establish read-only semantics.
func (m *ProjectModel) MCPReadClient() (readClient, error) {
	var client readClient
	queries := map[string]string{}
	for _, op := range m.Operations {
		if op.Kind == "query" {
			queries[op.Service+"/"+op.Method] = op.ScopeField
		}
	}
	seen := map[string]bool{}
	for _, svc := range m.PublicServices() {
		for _, method := range svc.Methods {
			name, declared := method.Meta["mcp_tool"]
			if !declared {
				continue
			}
			procedure := svc.FullName + "/" + method.ProtoName
			if !mcpToolName.MatchString(name) || seen[name] {
				return client, fmt.Errorf("%s: invalid or duplicate MCP tool name %q", procedure, name)
			}
			seen[name] = true
			key, query := queries[procedure]
			if !query || method.ClientStream || method.ServerStream || method.Transaction != "" || len(method.EmitsEvents) > 0 {
				return client, fmt.Errorf("%s: MCP read tools require an explicit unary query", procedure)
			}
			auth := method.Auth
			if auth == nil || auth.Public || len(auth.Permissions) != 1 || strings.TrimSpace(auth.Permissions[0]) == "" || key == "" || auth.ScopeField != key {
				return client, fmt.Errorf("%s: MCP read tools require one permission and a bound scope", procedure)
			}
			scope := messageField(method.Input, key)
			if scope == nil || scope.Desc.Kind() != protoreflect.StringKind || scope.Desc.IsList() || scope.Desc.HasPresence() || method.Input.APILevel == gofeaturespb.GoFeatures_API_OPAQUE {
				return client, fmt.Errorf("%s: expected a plain string scope field %q", procedure, key)
			}
			schema, err := mcpInputSchema(method.Input, scope, 0, sfopts.FieldFacts{})
			if err != nil {
				return client, err
			}
			client.Tools = append(client.Tools, readTool{Method: method, Name: name, Procedure: procedure, Permission: auth.Permissions[0], Scope: scope, Schema: schema})
			client.Packages = append(client.Packages, RequestPackageModel{method.InputAlias, method.InputImport}, RequestPackageModel{method.OutputAlias, method.OutputImport})
		}
	}
	if len(client.Tools) == 0 {
		return client, fmt.Errorf("no public RPC declares mcp_tool")
	}
	client.Packages = uniquePackages(client.Packages)
	return client, nil
}

// Project the supported ProtoJSON subset once, at generation time. Use wire
// field names throughout. The bound top-level field is never an argument.
func mcpInputSchema(msg *protogen.Message, scope *protogen.Field, depth int, parent sfopts.FieldFacts) (map[string]any, error) {
	if depth > 8 || msg.Desc.ParentFile().Package() == "google.protobuf" {
		return nil, fmt.Errorf("unsupported or recursive MCP input %s", msg.Desc.FullName())
	}
	props := map[string]any{}
	var required []string
	for _, field := range msg.Fields {
		if field == scope {
			continue
		}
		facts := parent.Child(field.Desc)
		name := string(field.Desc.Name())
		if facts.Required {
			required = append(required, name)
		}
		item := element(field)
		var value map[string]any
		switch item.Desc.Kind() {
		case protoreflect.StringKind:
			value = map[string]any{"type": "string"}
		case protoreflect.BoolKind:
			value = map[string]any{"type": "boolean"}
		case protoreflect.Int32Kind:
			value = map[string]any{"type": "integer"}
		case protoreflect.MessageKind:
			child, err := mcpInputSchema(item.Message, nil, depth+1, facts)
			if err != nil {
				return nil, err
			}
			value = child
		default:
			return nil, fmt.Errorf("unsupported MCP field %s", field.Desc.FullName())
		}
		if field.Desc.IsMap() {
			if field.Desc.MapKey().Kind() != protoreflect.StringKind {
				return nil, fmt.Errorf("expected string MCP map key on %s", field.Desc.FullName())
			}
			value = map[string]any{"type": "object", "additionalProperties": value}
			if facts.NonZero {
				value["minProperties"] = 1
			}
		} else if field.Desc.IsList() {
			value = map[string]any{"type": "array", "items": value}
		}
		mcpFieldConstraints(value, facts)
		props[name] = value
	}
	schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema, nil
}

// Only project constraints with matching JSON Schema units. The server
// remains authoritative for byte lengths, CEL, patterns and other rules.
func mcpFieldConstraints(value map[string]any, facts sfopts.FieldFacts) {
	bounds := func(unit string, b sfopts.Bounds) {
		minimum, maximum := b.Range()
		if facts.NonZero && (minimum == nil || *minimum == 0) {
			minimum = new(uint64(1))
		}
		if minimum != nil {
			if facts.IgnoreZero && !facts.HasPresence && !facts.NonZero && *minimum > 0 {
				value["anyOf"] = []map[string]any{{"max" + unit: 0}, {"min" + unit: *minimum}}
			} else {
				value["min"+unit] = *minimum
			}
		}
		if maximum != nil {
			value["max"+unit] = *maximum
		}
	}
	switch value["type"] {
	case "string":
		bounds("Length", facts.StringLength)
	case "array":
		bounds("Items", facts.Items)
		if facts.UniqueItems {
			value["uniqueItems"] = true
		}
	case "boolean":
		if facts.NonZero {
			value["const"] = true
		}
	case "integer":
		if facts.NonZero {
			value["not"] = map[string]int{"const": 0}
		}
	}
}
