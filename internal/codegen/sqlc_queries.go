package codegen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
)

// SQLCQuery describes one generated Querier method. Type names retain the
// spellings of the sqlc package. Only structured inputs and outputs have fields.
type SQLCQuery struct {
	Name, ParamType, ResultType string
	Params, ResultFields        map[string]string
}

// ScopedQuery retains the sqlc signature and the one parameter left after
// binding a primary key and, for three-field structs, a secondary key.
type ScopedQuery struct {
	SQLCQuery
	ValueField, ValueType string
}

// ScopedQueries groups queries by primary and secondary field name. An empty
// secondary name denotes a two-field struct. Each whitespace-separated list
// gives precedence to its first matching string field. Go templates visit
// string map keys in sorted order, so only the method lists need sorting here.
func (m *ProjectModel) ScopedQueries(primary, secondary string) map[string]map[string][]ScopedQuery {
	keys, subkeys := strings.Fields(primary), strings.Fields(secondary)
	groups := make(map[string]map[string][]ScopedQuery)
	for _, name := range slices.Sorted(maps.Keys(m.Queries)) {
		q := m.Queries[name]
		if len(q.Params) != 2 && len(q.Params) != 3 {
			continue
		}
		key := q.stringKey(keys, "")
		if key == "" {
			continue
		}
		sub := ""
		if len(q.Params) == 3 {
			sub = q.stringKey(subkeys, key)
			if sub == "" {
				continue
			}
		}
		if groups[key] == nil {
			groups[key] = make(map[string][]ScopedQuery)
		}
		for field, typ := range q.Params {
			if field != key && field != sub {
				groups[key][sub] = append(groups[key][sub], ScopedQuery{SQLCQuery: q, ValueField: field, ValueType: typ})
			}
		}
	}
	return groups
}

func (q SQLCQuery) stringKey(keys []string, except string) string {
	for _, field := range keys {
		if field != except && q.Params[field] == "string" {
			return field
		}
	}
	return ""
}

func (m *ProjectModel) Query(name string) (SQLCQuery, error) {
	q, ok := m.Queries[name]
	if !ok {
		return q, fmt.Errorf("unknown sqlc query %q", name)
	}
	return q, nil
}

// ReadSQLCQueries consumes the generated interface, not SQL text or business
// source. Parsing does not require resolving dependencies before go mod tidy.
func ReadSQLCQueries(root string) (map[string]SQLCQuery, error) {
	base, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = base.Close() }()
	const dir = "internal/queries"
	entries, err := fs.ReadDir(base.FS(), dir)
	if err != nil {
		return nil, err
	}
	structs := map[string]map[string]string{}
	var methods *ast.InterfaceType
	for _, entry := range entries {
		name := entry.Name()
		if name != "querier.go" && name != "models.go" && !strings.HasSuffix(name, ".sql.go") {
			continue
		}
		raw, err := base.ReadFile(dir + "/" + name)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if !ast.IsGenerated(file) || file.Name.Name != "db" {
			return nil, fmt.Errorf("expected generated sqlc package db in %s", name)
		}
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, spec := range group.Specs {
				t := spec.(*ast.TypeSpec)
				key := t.Name.Name
				if name == "querier.go" && key == "Querier" {
					methods, _ = t.Type.(*ast.InterfaceType)
				}
				s, ok := t.Type.(*ast.StructType)
				if !ok {
					continue
				}
				if structs[key] != nil {
					return nil, fmt.Errorf("duplicate sqlc type %s", key)
				}
				fields := map[string]string{}
				for _, f := range s.Fields.List {
					for _, id := range f.Names {
						fields[id.Name] = types.ExprString(f.Type)
					}
				}
				structs[key] = fields
			}
		}
	}
	if methods == nil || len(methods.Methods.List) == 0 {
		return nil, fmt.Errorf("missing sqlc Querier methods")
	}
	queries := map[string]SQLCQuery{}
	for _, method := range methods.Methods.List {
		fn, ok := method.Type.(*ast.FuncType)
		if !ok || len(method.Names) != 1 || fn.Params.NumFields() < 1 || fn.Params.NumFields() > 2 ||
			types.ExprString(fn.Params.List[0].Type) != "context.Context" || fn.Results.NumFields() < 1 || fn.Results.NumFields() > 2 ||
			types.ExprString(fn.Results.List[len(fn.Results.List)-1].Type) != "error" {
			return nil, fmt.Errorf("invalid sqlc Querier signature %s", types.ExprString(method.Type))
		}
		q := SQLCQuery{Name: method.Names[0].Name}
		if _, exists := queries[q.Name]; exists {
			return nil, fmt.Errorf("duplicate sqlc query %s", q.Name)
		}
		if len(fn.Params.List) == 2 {
			q.ParamType = types.ExprString(fn.Params.List[1].Type)
			q.Params = structs[q.ParamType]
			if strings.HasSuffix(q.ParamType, "Params") && q.Params == nil {
				return nil, fmt.Errorf("missing sqlc parameters %s", q.ParamType)
			}
		}
		if len(fn.Results.List) == 2 {
			q.ResultType = types.ExprString(fn.Results.List[0].Type)
			q.ResultFields = structs[strings.TrimPrefix(q.ResultType, "[]")]
		}
		queries[q.Name] = q
	}
	return queries, nil
}
