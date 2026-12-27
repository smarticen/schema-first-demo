package goprobe

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"schema-first-demo/internal/semantics"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// WalkRoute and GetServiceInfo expose the routes, but not the operation used
// by middleware or which method a handler invokes. Read those bindings from
// the same build-selected files. Do not call application RPCs to discover them.
type route struct{ Method, Path string }

// Pattern is Gorilla's actual path regexp, independent of capture names.
// Matched is the winning template for a concrete (parameter-free) path.
type observedRoute struct{ Method, Path, Pattern, Matched string }

type handler struct{ operation, method string }

type bindings struct {
	grpc         map[string]handler
	grpcSymbols  map[string]string
	methods      map[string]bool
	rest         map[route][]handler
	connect      map[string]handler
	fields       map[string]string
	middleware   map[string]bool
	setOperation bool
}

// Embedding UnimplementedXServer lets a missing RPC compile and register.
// Check the receiver's own method set in build-selected service files.
// Application-defined method bodies and their business logic remain opaque.
func (b *bindings) scanService(f *ast.File) {
	if b.methods == nil {
		b.methods = map[string]bool{}
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Body == nil {
			continue
		}
		recv := ast.Unparen(fn.Recv.List[0].Type)
		if ptr, ok := recv.(*ast.StarExpr); ok {
			recv = ast.Unparen(ptr.X)
		}
		if id, ok := recv.(*ast.Ident); ok {
			b.methods[id.Name+"."+fn.Name.Name] = true
		}
	}
}

func name(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	case *ast.BasicLit:
		s, _ := strconv.Unquote(v.Value)
		return s
	}
	return ""
}

func (b *bindings) scan(f *ast.File, pkg string, server bool) {
	if b.grpc == nil {
		b.grpc = map[string]handler{}
		b.grpcSymbols = map[string]string{}
		b.rest = map[route][]handler{}
		b.connect = map[string]handler{}
		b.fields = map[string]string{}
		b.middleware = map[string]bool{}
	}
	if server {
		b.scanServer(f)
		return
	}
	// Each generated file declares operation constants before its handlers.
	// HTTP handlers can appear after registration, so resolve those in a
	// second pass.
	constants := map[string]string{}
	handlers := map[string]handler{}
	for _, d := range f.Decls {
		switch v := d.(type) {
		case *ast.GenDecl:
			if v.Tok == token.CONST {
				for _, spec := range v.Specs {
					value := spec.(*ast.ValueSpec)
					if len(value.Values) == 1 {
						constants[value.Names[0].Name] = name(value.Values[0])
					}
				}
			}
		case *ast.FuncDecl:
			if strings.HasSuffix(v.Name.Name, "_Handler") {
				handlers[v.Name.Name] = readHandler(v, constants)
			}
		}
	}
	for n := range ast.Preorder(f) {
		switch v := n.(type) {
		case *ast.CallExpr:
			if name(v.Fun) == "Handle" && len(v.Args) >= 3 {
				if fn, ok := v.Args[2].(*ast.CallExpr); ok {
					r := route{name(v.Args[0]), name(v.Args[1])}
					b.rest[r] = append(b.rest[r], handlers[name(fn.Fun)])
				}
			}
		case *ast.ValueSpec:
			if len(v.Names) == 1 && strings.HasSuffix(v.Names[0].Name, "_ServiceDesc") {
				service := strings.TrimSuffix(v.Names[0].Name, "_ServiceDesc")
				b.scanGRPC(v, pkg, service, handlers)
			}
		}
	}
}

func (b *bindings) scanServer(f *ast.File) {
	for _, n := range f.Decls {
		switch v := n.(type) {
		case *ast.GenDecl:
			if v.Tok != token.TYPE {
				continue
			}
			for _, spec := range v.Specs {
				typ := spec.(*ast.TypeSpec)
				t, ok := typ.Type.(*ast.StructType)
				if !ok || typ.Name.Name != "Registrar" {
					continue
				}
				for _, field := range t.Fields.List {
					if ptr, ok := field.Type.(*ast.StarExpr); ok && len(field.Names) == 1 {
						b.fields[field.Names[0].Name] = name(ptr.X)
					}
				}
			}
		case *ast.FuncDecl:
			fn := v.Name.Name
			switch fn {
			case "NewGRPCServer", "NewHTTPServer":
				b.middleware[fn] = serverChain(v)
				continue
			case "connectUnary", "connectServerStream", "registerConnect", "connectRoute":
			default:
				continue
			}
			var applies bool
			for node := range ast.Preorder(v) {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					continue
				}
				switch fn {
				case "registerConnect":
					if len(call.Args) == 3 {
						if sel, ok := call.Args[2].(*ast.SelectorExpr); ok {
							b.connect[name(call.Args[1])] = handler{name(call.Fun), name(sel.X) + "." + sel.Sel.Name}
						}
					}
				case "connectRoute":
					if name(call.Fun) == "SetOperation" && len(call.Args) == 2 {
						id, ok := call.Args[1].(*ast.Ident)
						b.setOperation = ok && id.Name == "operation"
					}
				case "connectUnary", "connectServerStream":
					applies = applies || name(call.Fun) == "Middleware"
				}
			}
			b.middleware[fn] = applies
		}
	}
}

func (b *bindings) scanGRPC(spec *ast.ValueSpec, pkg, service string, handlers map[string]handler) {
	for n := range ast.Preorder(spec) {
		body, ok := n.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var method, h string
		for _, e := range body.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				switch name(kv.Key) {
				case "MethodName", "StreamName":
					method = name(kv.Value)
				case "Handler":
					h = name(kv.Value)
				}
			}
		}
		if method != "" {
			id := pkg + "." + service + "." + method
			b.grpc[id] = handlers[h]
			b.grpcSymbols[id] = pkg + "." + h
		}
	}
}

func readHandler(fn *ast.FuncDecl, constants map[string]string) handler {
	var out handler
	var http, middleware bool
	for n := range ast.Preorder(fn) {
		switch v := n.(type) {
		case *ast.KeyValueExpr:
			if name(v.Key) == "FullMethod" {
				out.operation = constants[name(v.Value)]
			}
		case *ast.CallExpr:
			sel, ok := v.Fun.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			middleware = middleware || sel.Sel.Name == "Middleware"
			if sel.Sel.Name == "SetOperation" && len(v.Args) == 2 {
				http = true
				out.operation = constants[name(v.Args[1])]
			}
			recv := sel.X
			if t, ok := recv.(*ast.TypeAssertExpr); ok {
				recv = t.X
			}
			if name(recv) == "srv" {
				if out.method != "" && out.method != sel.Sel.Name {
					return handler{method: "<inconsistent>"}
				}
				out.method = sel.Sel.Name
			}
		}
	}
	if http && !middleware {
		out.operation = "<no middleware>"
	}
	return out
}

func (b *bindings) checkBindings(pkg, service string, m *descriptorpb.MethodDescriptorProto, op string, connect bool, routes *[]route) error {
	if !b.methods[service+"."+m.GetName()] {
		return fmt.Errorf("missing explicit handler for %s on service.%s (an embedded Unimplemented server is insufficient)", op, service)
	}
	h := b.grpc[pkg+"."+service+"."+m.GetName()]
	if h.method != m.GetName() || (!m.GetClientStreaming() && !m.GetServerStreaming() && h.operation != op) {
		return fmt.Errorf("gRPC binding %s calls %q with operation %q", op, h.method, h.operation)
	}
	if connect && !m.GetClientStreaming() {
		h = b.connect[op]
		want := "connectUnary"
		if m.GetServerStreaming() {
			want = "connectServerStream"
		}
		field, method, _ := strings.Cut(h.method, ".")
		if !b.setOperation || !b.middleware[want] || h.operation != want || b.fields[field] != service || method != m.GetName() {
			return fmt.Errorf("invalid Connect binding %s expected %s for %s, found %s %s", op, want, service, h.operation, h.method)
		}
		*routes = append(*routes, route{"POST", "/rpc" + op})
	}
	rule, _ := proto.GetExtension(m.GetOptions(), annotations.E_Http).(*annotations.HttpRule)
	if rule == nil {
		return nil
	}
	for _, r := range append([]*annotations.HttpRule{rule}, rule.GetAdditionalBindings()...) {
		verb, p := semantics.HTTPPattern(r)
		if m.GetClientStreaming() {
			verb = "GET"
		}
		actual := route{verb, kratosPath(p)}
		if got := b.rest[actual]; !slices.Contains(got, handler{op, m.GetName()}) {
			return fmt.Errorf("REST binding %s %s expected %s, found %v", verb, p, op, got)
		}
		*routes = append(*routes, route{verb, path.Join("/", actual.Path)})
	}
	return nil
}

func compareRoutes(want []route, got []observedRoute) error {
	counts := map[route]int{}
	for _, r := range want {
		counts[r]++
	}
	first := map[route]string{}
	for _, entry := range got {
		r := route{entry.Method, entry.Path}
		if counts[r] == 0 {
			return fmt.Errorf("unexpected HTTP registration %s %s", r.Method, r.Path)
		}
		counts[r]--
		key := route{r.Method, entry.Pattern}
		if previous, ok := first[key]; ok {
			return fmt.Errorf("HTTP route %s %s is shadowed by equivalent earlier route %s", r.Method, r.Path, previous)
		}
		first[key] = r.Path
		if !strings.Contains(r.Path, "{") && entry.Matched != r.Path {
			return fmt.Errorf("HTTP route %s %s is unreachable: router matched %q", r.Method, r.Path, entry.Matched)
		}
	}
	for _, r := range want {
		if counts[r] != 0 {
			return fmt.Errorf("missing HTTP registration %s %s", r.Method, r.Path)
		}
	}
	return nil
}

// Kratos expresses google.api.http path templates as mux constraints.
var substitution = regexp.MustCompile("[{]([^{}=]+)=([^{}]+)[}]")

func kratosPath(pattern string) string {
	return substitution.ReplaceAllStringFunc(pattern, func(s string) string {
		key, pattern, _ := strings.Cut(s[1:len(s)-1], "=")
		segments := strings.Split(pattern, "/")
		for i, part := range segments {
			switch part {
			case "*":
				segments[i] = "[^/]+"
			case "**":
				segments[i] = ".*"
			default:
				segments[i] = regexp.QuoteMeta(part)
			}
		}
		return "{" + key + ":" + strings.Join(segments, "/") + "}"
	})
}
