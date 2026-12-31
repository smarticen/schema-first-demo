package codegen

import (
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strconv"

	"google.golang.org/protobuf/compiler/protogen"
)

// The application implements only the hooks and RPCs selected by its schema.
func (model *ProjectModel) applicationPort(b *Bindings) ([]byte, error) {
	g := new(protogen.Plugin).NewGeneratedFile("application_gen.go", protogen.GoImportPath(model.GoModule+"/internal/biz"))
	g.P(generatedHeader, "package biz")
	g.P("type ", b.Application, " interface {")
	declared := map[string]bool{}
	declare := func(name string) error {
		if !token.IsIdentifier(name) || !token.IsExported(name) {
			return fmt.Errorf("invalid application method %q", name)
		}
		if declared[name] {
			return fmt.Errorf("duplicate application method %q", name)
		}
		declared[name] = true
		return nil
	}
	for _, svc := range model.PublicServices() {
		if svc.Cell != nil && len(svc.Cell.Queries) != 0 {
			name := "Provide" + svc.Resource + "Effects"
			if err := declare(name); err != nil {
				return nil, err
			}
			g.P(name, "() ", svc.Resource, "Effects")
		}
		for _, method := range svc.Methods {
			if method.Composition != nil || svc.IsCRUD && method.CRUDRole != "" {
				continue
			}
			rpcPortMethod(g, model.contractPackage(svc), method)
			if err := declare(method.GoName); err != nil {
				return nil, err
			}
		}
	}
	ctx := protogen.GoImportPath("context").Ident("Context")
	id := protogen.GoImportPath("github.com/google/uuid").Ident("UUID")
	hooks := make(map[string]bool, len(b.Hooks))
	for _, name := range b.Hooks {
		if hooks[name] {
			return nil, fmt.Errorf("duplicate CRUD hook %q", name)
		}
		hooks[name] = true
	}
	for _, svc := range model.PublicServices() {
		if !svc.IsCRUD {
			continue
		}
		for _, method := range svc.Methods {
			switch method.CRUDRole {
			case "create", "update", "delete", "get", "list":
			default:
				continue
			}
			for _, prefix := range []string{"Before", "After"} {
				name := prefix + method.GoName
				if !hooks[name] {
					continue
				}
				delete(hooks, name)
				if err := declare(name); err != nil {
					return nil, err
				}
				switch method.CRUDRole {
				case "create", "update":
					g.P(name, "(", ctx, ", *", svc.Resource, ") error")
				case "delete":
					if prefix == "Before" {
						g.P(name, "(", ctx, ", ", id, ") (", ctx, ", error)")
					} else {
						g.P(name, "(", ctx, ", ", id, ") error")
					}
				case "get":
					if prefix == "Before" {
						g.P(name, "(", ctx, ", ", id, ") (", ctx, ", error)")
					} else {
						g.P(name, "(", ctx, ", *", svc.Resource, ") error")
					}
				case "list":
					if prefix == "Before" {
						g.P(name, "(", ctx, ", *ListOptions) (", ctx, ", error)")
					} else {
						g.P(name, "(", ctx, ", []*", svc.Resource, ") error")
					}
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(hooks)) {
		return nil, fmt.Errorf("unknown CRUD hook %q", name)
	}
	for _, hook := range []struct {
		enabled bool
		name    string
		args    []any
	}{
		{b.Principal != "", b.Principal, []any{ctx, ") (string, []string, []string, []string, error)"}},
		{b.Middleware != "", b.Middleware, []any{ctx, ", ", protogen.GoImportPath("google.golang.org/protobuf/reflect/protoreflect").Ident("Message"), ", string, string) (", ctx, ", error)"}},
		{b.ResponseGuard != "", b.ResponseGuard, []any{ctx, ", ", protogen.GoImportPath("google.golang.org/protobuf/reflect/protoreflect").Ident("Message"), ") error"}},
		{b.Local != "", "LocalEnabled", []any{") bool"}},
		{b.Local != "", "LocalData", []any{") any"}},
		{b.Downloads != "", "Download", []any{ctx, ", ", protogen.GoImportPath("net/url").Ident("Values"), ") ([]byte, string, string, error)"}},
		{b.DownloadAuth != "", b.DownloadAuth, []any{ctx, ", ", protogen.GoImportPath("net/url").Ident("Values"), ", string, string) (", ctx, ", error)"}},
		{b.DownloadGuard != "", b.DownloadGuard, []any{ctx, ", ", protogen.GoImportPath("net/url").Ident("Values"), ") error"}},
		{b.Schedule != "", "Tick", []any{ctx, ", ", protogen.GoImportPath("time").Ident("Time"), ", *", protogen.GoImportPath("log/slog").Ident("Logger"), ")"}},
	} {
		if !hook.enabled {
			continue
		}
		if err := declare(hook.name); err != nil {
			return nil, err
		}
		g.P(append([]any{hook.name, "("}, hook.args...)...)
	}
	msg := protogen.GoImportPath("google.golang.org/protobuf/reflect/protoreflect").Ident("Message")
	guards := map[string]bool{}
	for _, op := range model.Operations {
		name := op.DeliveryGuard
		if name == "" || guards[name] {
			continue
		}
		if err := declare(name); err != nil {
			return nil, err
		}
		guards[name] = true
		g.P(name, "(", ctx, ", ", msg, ", ", msg, ") error")
	}
	handlers := slices.Sorted(maps.Keys(b.HTTPHandlers))
	for _, name := range handlers {
		if err := declare(name); err != nil {
			return nil, err
		}
		g.P(name, "() ", protogen.GoImportPath("net/http").Ident("Handler"))
	}
	g.P("}")
	if b.Middleware != "" {
		model.requestOperations(g)
	}
	if len(guards) != 0 {
		g.P("func OperationDeliveryGuard(app ", b.Application, ", operation string) func(", ctx, ", ", msg, ", ", msg, ") error {")
		g.P("switch operation {")
		for _, op := range model.Operations {
			if op.DeliveryGuard != "" {
				g.P("case ", strconv.Quote("/"+op.Service+"/"+op.Method), ": return app.", op.DeliveryGuard)
			}
		}
		g.P("}; return nil }")
		g.P("func CheckOperationDelivery(ctx ", ctx, ", app ", b.Application, ", operation string, request, reply ", msg, ") error {")
		g.P("if guard := OperationDeliveryGuard(app, operation); guard != nil { return guard(ctx, request, reply) }; return nil }")
	}
	for _, name := range handlers {
		g.P("const ", name, "Prefix = ", strconv.Quote(b.HTTPHandlers[name]))
	}
	if b.Cookie != "" && len(handlers) > 0 {
		g.P("const SessionCookieName = ", strconv.Quote(b.Cookie))
	}
	for _, svc := range model.Services {
		// CRUD overrides can delegate to the default implementation without recursion.
		if !svc.IsCRUD {
			continue
		}
		g.P("type ", svc.Resource, "Actions interface {")
		g.P("Transaction")
		for _, method := range svc.Methods {
			if method.CRUDRole != "" {
				crudPortMethod(g, svc, method)
			}
		}
		g.P("}")
	}
	if b.Cookie != "" {
		g.P("type SessionState struct { Token string; Changed bool }")
		g.P("type sessionKey struct{}")
		g.P("func WithSession(ctx ", ctx, ", state *SessionState) ", ctx, " { return ", protogen.GoImportPath("context").Ident("WithValue"), "(ctx, sessionKey{}, state) }")
		g.P("func Session(ctx ", ctx, ") *SessionState { state, _ := ctx.Value(sessionKey{}).(*SessionState); return state }")
	}
	return g.Content()
}

// A transport identifies an RPC by its complete operation, never by its input type.
func (model *ProjectModel) requestOperations(g *protogen.GeneratedFile) {
	ctx := protogen.GoImportPath("context")
	name := protogen.GoImportPath("google.golang.org/protobuf/reflect/protoreflect").Ident("FullName")
	g.P("// RPCInfo describes the declared endpoint. Resource and CRUDRole are empty outside generated CRUD services.")
	g.P("type RPCInfo struct { Method, Resource, CRUDRole, ScopeField string; Input ", name, "; Public bool }")
	g.P("type rpcOperationKey struct{}")
	g.P("func WithRPCOperation(ctx ", ctx.Ident("Context"), ", path string) ", ctx.Ident("Context"), " { return ", ctx.Ident("WithValue"), "(ctx, rpcOperationKey{}, path) }")
	g.P("var rpcByPath = map[string]RPCInfo{")
	for _, svc := range model.PublicServices() {
		for _, method := range svc.Methods {
			path := "/" + svc.FullName + "/" + method.ProtoName
			g.P(strconv.Quote(path), ": {Method: ", strconv.Quote(method.GoName), ", Input: ", strconv.Quote(string(method.Input.Desc.FullName())), ",")
			if svc.IsCRUD {
				g.P("Resource: ", strconv.Quote(svc.Slug), ", CRUDRole: ", strconv.Quote(method.CRUDRole), ",")
			}
			if auth := method.Auth; auth != nil {
				g.P("ScopeField: ", strconv.Quote(auth.ScopeField), ", Public: ", auth.Public, ",")
			}
			g.P("},")
		}
	}
	g.P("}")
	g.P("// LookupRPC rejects missing, mismatched and unknown transport operations.")
	g.P("// Direct calls with no transport may only use an unambiguous input type.")
	g.P("func LookupRPC(ctx ", ctx.Ident("Context"), ", input ", name, ") (RPCInfo, bool) {")
	g.P("if path, bound := ctx.Value(rpcOperationKey{}).(string); bound {")
	g.P("op, ok := rpcByPath[path]; if !ok || op.Input != input { return RPCInfo{}, false }; return op, true }")
	g.P("var result RPCInfo")
	g.P("for _, op := range rpcByPath { if op.Input == input { if result.Method != \"\" { return RPCInfo{}, false }; result = op } }")
	g.P("return result, result.Method != \"\" }")
}

func crudPortMethod(g *protogen.GeneratedFile, svc *ServiceModel, m *MethodModel) {
	ctx := protogen.GoImportPath("context").Ident("Context")
	id := protogen.GoImportPath("github.com/google/uuid").Ident("UUID")
	switch m.CRUDRole {
	case "create", "update":
		g.P(m.GoName, "(", ctx, ", *", svc.Resource, ") (*", svc.Resource, ", error)")
	case "get":
		g.P(m.GoName, "(", ctx, ", ", id, ") (*", svc.Resource, ", error)")
	case "delete":
		g.P(m.GoName, "(", ctx, ", ", id, ") error")
	case "list":
		g.P(m.GoName, "(", ctx, ", ...ListOption) ([]*", svc.Resource, ", error)")
	}
}

func rpcPortMethod(g *protogen.GeneratedFile, domain protogen.GoImportPath, m *MethodModel) {
	ctx := protogen.GoImportPath("context").Ident("Context")
	in := "*" + g.QualifiedGoIdent(domain.Ident(m.Input.GoIdent.GoName))
	out := "*" + g.QualifiedGoIdent(domain.Ident(m.Output.GoIdent.GoName))
	if m.ClientStream {
		in = "func() (" + in + ", error)"
	}
	if m.ServerStream {
		g.P(m.GoName, "(", ctx, ", ", in, ", func(", out, ") error) error")
	} else {
		g.P(m.GoName, "(", ctx, ", ", in, ") (", out, ", error)")
	}
}
