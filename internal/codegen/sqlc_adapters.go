package codegen

import (
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"
)

type sqlcAdapters struct {
	Package, GoModule string
	Imports           []string
	Groups            map[string]map[string]ListProjection
	Scopes            map[string]map[string][]ScopedQuery
	Steps             []scopeStep
	Named             []namedQuery
}

// This preset consumes fresh sqlc types in a Go application. Standalone
// descriptor plugins have no query inventory.
func sqlcAdapterInput(ct CustomTemplate, model *ProjectModel) (any, error) {
	plan := sqlcAdapters{Package: path.Base(ct.Out), GoModule: model.GoModule}
	if !token.IsIdentifier(plan.Package) || plan.Package == "_" || plan.Package == "main" {
		return nil, fmt.Errorf("invalid adapter package %q", plan.Package)
	}
	data, _ := model.Data.(map[string]any)
	if len(data) == 0 {
		return nil, fmt.Errorf("expected scopes or projections")
	}
	imports := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(data)) {
		spec, _ := data[key].(map[string]any)
		switch key {
		case "projections":
			groups, err := model.ListProjections(spec)
			if err != nil {
				return nil, err
			}
			plan.Groups = groups
			for _, group := range groups {
				for _, projection := range group {
					for _, f := range projection.Fields {
						if f.Cast != "" {
							imports["errors"], imports["math"] = true, true
						}
					}
				}
			}
		case "scopes":
			if err := plan.adapterScopes(model, spec, imports); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unknown sqlc adapter section %q", key)
		}
	}
	if err := plan.checkScopeNames(); err != nil {
		return nil, err
	}
	plan.Imports = slices.Sorted(maps.Keys(imports))
	return plan, nil
}

// Named queries can introduce additional secondary selectors. Check the
// complete receiver set before rendering: Go cannot overload methods.
func (plan *sqlcAdapters) checkScopeNames() error {
	receivers := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(plan.Scopes)) {
		group := plan.Scopes[key]
		for _, q := range group[""] {
			if _, ok := group[q.Name]; ok {
				return fmt.Errorf("sqlc query %s.%s conflicts with secondary scope selector", key, q.Name)
			}
		}
		for _, sub := range slices.Sorted(maps.Keys(group)) {
			if sub == "" {
				continue
			}
			name := scopeReceiver(key, sub)
			if prev := receivers[name]; prev != "" {
				return fmt.Errorf("sqlc scopes %s and %s.%s generate the same receiver %s", prev, key, sub, name)
			}
			receivers[name] = key + "." + sub
		}
		if query, ok := strings.CutPrefix(key, "Project"); ok {
			for _, projections := range plan.Groups {
				if _, exists := projections[query]; exists {
					return fmt.Errorf("sqlc scope %s conflicts with projection for %s", key, query)
				}
			}
		}
	}
	return nil
}

func scopeReceiver(key, sub string) string {
	return "by" + key + "And" + sub
}

func scopeNames(value any) (string, error) {
	names, ok := value.([]any)
	if !ok || len(names) == 0 {
		return "", fmt.Errorf("expected nonempty list of sqlc field names")
	}
	var ordered []string
	for _, v := range names {
		name, _ := v.(string)
		if !token.IsIdentifier(name) || !token.IsExported(name) || slices.Contains(ordered, name) {
			return "", fmt.Errorf("invalid or repeated sqlc key %q", name)
		}
		ordered = append(ordered, name)
	}
	return strings.Join(ordered, " "), nil
}

func (plan *sqlcAdapters) adapterScopes(m *ProjectModel, spec map[string]any, imports map[string]bool) error {
	primary, err := scopeNames(spec["primary"])
	if err != nil {
		return fmt.Errorf("scopes.primary: %w", err)
	}
	var secondary string
	if v, ok := spec["secondary"]; ok {
		secondary, err = scopeNames(v)
		if err != nil {
			return fmt.Errorf("scopes.secondary: %w", err)
		}
	}
	for key := range spec {
		if key != "primary" && key != "secondary" && key != "named" {
			return fmt.Errorf("scopes accepts only primary, secondary and named")
		}
	}
	plan.Scopes = m.ScopedQueries(primary, secondary)
	if raw, ok := spec["named"]; ok {
		names, err := scopeNames(raw)
		if err != nil {
			return fmt.Errorf("scopes.named: %w", err)
		}
		if err := plan.namedScopes(m, strings.Fields(names), strings.Fields(primary), strings.Fields(secondary), imports); err != nil {
			return fmt.Errorf("scopes.named: %w", err)
		}
	}
	if len(plan.Scopes) == 0 {
		return fmt.Errorf("no sqlc query matches scopes")
	}
	imports["context"] = true
	for _, group := range plan.Scopes {
		for _, methods := range group {
			for i := range methods {
				q := &methods[i]
				if q.ValueType, err = adapterType(q.ValueType, imports); err != nil {
					return fmt.Errorf("%s: %w", q.Name, err)
				}
				if q.ResultType, err = adapterType(q.ResultType, imports); err != nil {
					return fmt.Errorf("%s: %w", q.Name, err)
				}
			}
		}
	}
	return nil
}

// Only qualify familiar scalar, sqlc package and standard library types.
// A custom driver type needs an explicit template with its import path.
func adapterType(typ string, imports map[string]bool) (string, error) {
	if typ == "" {
		return "", nil
	}
	name := strings.TrimPrefix(typ, "[]")
	if _, ok := types.Universe.Lookup(name).(*types.TypeName); ok && name != "comparable" {
		return typ, nil
	}
	if token.IsIdentifier(name) && token.IsExported(name) {
		return strings.TrimSuffix(typ, name) + "queries." + name, nil
	}
	switch name {
	case "sql.RawBytes", "sql.Result", "sql.NullBool", "sql.NullByte", "sql.NullFloat64",
		"sql.NullInt16", "sql.NullInt32", "sql.NullInt64", "sql.NullString", "sql.NullTime":
		imports["database/sql"] = true
	case "time.Time":
		imports["time"] = true
	case "json.RawMessage":
		imports["encoding/json"] = true
	default:
		return "", fmt.Errorf("unsupported scoped sqlc type %q, use a custom template", typ)
	}
	return typ, nil
}

type scopeStep struct {
	Parent, Field, Type, Receiver string
}

type namedQuery struct {
	Name, ParamType, ResultType, Receiver string
	Fields                                map[string]string
}

// Bind all remaining fields by name, in stable order independent of the SQL
// dialect. Only the complete chain exposes the query. Share identical prefixes.
func (plan *sqlcAdapters) namedScopes(m *ProjectModel, names, primary, secondary []string, imports map[string]bool) error {
	steps := map[string]scopeStep{}
	for key, group := range plan.Scopes {
		for sub, methods := range group {
			for _, method := range methods {
				steps[scopeReceiver(key, sub)+"."+method.Name] = scopeStep{}
			}
		}
	}
	slices.Sort(names)
	for _, name := range names {
		q, err := m.Query(name)
		if err != nil {
			return err
		}
		key := q.stringKey(primary, "")
		sub := q.stringKey(secondary, key)
		if key == "" || sub == "" || len(q.Params) < 4 || len(q.Params) > 7 {
			return fmt.Errorf("%s requires four to seven fields including primary and secondary string keys", name)
		}
		if plan.Scopes[key] == nil {
			plan.Scopes[key] = map[string][]ScopedQuery{}
		}
		if _, ok := plan.Scopes[key][sub]; !ok {
			plan.Scopes[key][sub] = nil
		}
		result, err := adapterType(q.ResultType, imports)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		method := namedQuery{name, q.ParamType, result, scopeReceiver(key, sub), map[string]string{key: "primary", sub: "secondary"}}
		for _, field := range slices.Sorted(maps.Keys(q.Params)) {
			if field == key || field == sub {
				continue
			}
			typ, err := adapterType(q.Params[field], imports)
			if err != nil || typ == "any" || !token.IsExported(field) {
				return fmt.Errorf("%s: unsupported field %s %s", name, field, q.Params[field])
			}
			path := method.Receiver + "." + field
			step, ok := steps[path]
			if !ok {
				step = scopeStep{method.Receiver, field, typ, fmt.Sprintf("namedScope%d", len(plan.Steps))}
				plan.Steps = append(plan.Steps, step)
				steps[path] = step
			} else if step.Type != typ {
				return fmt.Errorf("%s: conflicting query or field type at %s", name, path)
			}
			for k, selector := range method.Fields {
				method.Fields[k] = "parent." + selector
			}
			method.Fields[field] = "value"
			method.Receiver = step.Receiver
		}
		path := method.Receiver + "." + name
		if _, exists := steps[path]; exists {
			return fmt.Errorf("query conflicts with field at %s", path)
		}
		steps[path] = scopeStep{}
		plan.Named = append(plan.Named, method)
	}
	return nil
}
