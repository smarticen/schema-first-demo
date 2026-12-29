package goprobe

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"os"
	"path/filepath"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin/sfpolicy"

	"google.golang.org/protobuf/compiler/protogen"
)

// A registered service and a correct policy table are insufficient if the
// request bypasses validation. Inspect the dependency chain in the selected
// constructor. Additional application middleware (e.g. access(work)) is fine.
func serverChain(fn *ast.FuncDecl) bool {
	if fn.Body == nil {
		return false
	}
	transport := "http"
	if fn.Name.Name == "NewGRPCServer" {
		transport = "grpc"
	}

	var attached, used bool
	for i, stmt := range fn.Body.List {
		assign, ok := stmt.(*ast.AssignStmt)
		var target string
		if ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				target = id.Name
			}
		}
		switch target {
		case "chain":
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if attached || !ok || assign.Tok != token.DEFINE || call.Ellipsis.IsValid() ||
				types.ExprString(call.Fun) != "registrar.requestChain" || len(call.Args) == 0 ||
				types.ExprString(call.Args[0]) != "validate.Validator(validateRequest(protoValidator))" {
				return false
			}
			for _, extra := range call.Args[1:] {
				if changesPolicy(extra) {
					return false
				}
			}
			attached = true
		case "opts":
			if !attached || assign.Tok != token.DEFINE {
				return false
			}
			options, ok := assign.Rhs[0].(*ast.CompositeLit)
			if !ok {
				return false
			}
			for _, element := range options.Elts {
				if types.ExprString(element) == transport+".Middleware(chain...)" {
					if used {
						return false
					}
					used = true
				} else if changesPolicy(element) {
					return false
				}
			}
		case "srv":
			if !used || types.ExprString(assign.Rhs[0]) != transport+".NewServer(opts...)" {
				return false
			}
			// GetServiceInfo cannot tell whether a stream guard received
			// the validated policy chain or a replacement middleware.
			return registeredServer(transport, fn.Body.List[i+1:])
		default:
			if !preservesChain(stmt) {
				return false
			}
		}
	}
	return false
}

// The slices share their backing arrays with the transport. Outside the
// verified append and constructor calls, only allow read-only size queries.
// This also catches copy, clear, reslicing, aliases and closure captures.
func changesPolicy(root ast.Node, allowed ...ast.Node) bool {
	safe := make(map[ast.Node]bool, len(allowed))
	for _, n := range allowed {
		safe[n] = true
	}
	for node := range ast.Preorder(root) {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			safe[n.Sel] = true // An unrelated field may also be named opts.
		case *ast.Ident:
			if (n.Name == "chain" || n.Name == "opts") && !safe[n] {
				return true
			}
		case *ast.CallExpr:
			switch types.ExprString(n.Fun) {
			case "len", "cap":
				if len(n.Args) == 1 {
					safe[ast.Unparen(n.Args[0])] = true
				}
			case "validateAfterAuth", "validate.Validator", "validateRequest", "registrar.Middlewares", "registrar.requestChain", "http.Middleware", "grpc.Middleware":
				return true
			}
		}
	}
	return false
}

// Conditional configuration may append server options. An alternate return,
// overwritten chain element or reset option list bypasses the checked path.
func preservesChain(stmt ast.Stmt) bool {
	valid := true
	var allowed []ast.Node
	ast.Inspect(stmt, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			valid = false
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				base := ast.Unparen(lhs)
				index, indexed := base.(*ast.IndexExpr)
				if indexed {
					base = ast.Unparen(index.X)
				}
				switch types.ExprString(base) {
				case "chain", "registrar", "protoValidator":
					valid = false
				case "opts":
					call, ok := n.Rhs[0].(*ast.CallExpr)
					if indexed || n.Tok != token.ASSIGN || len(n.Rhs) != 1 || len(n.Lhs) != 1 || !ok || types.ExprString(call.Fun) != "append" ||
						len(call.Args) == 0 || types.ExprString(call.Args[0]) != "opts" {
						valid = false
					} else {
						allowed = append(allowed, base, call.Args[0])
					}
				}
			}
		}
		return valid
	})
	return valid && !changesPolicy(stmt, allowed...)
}

func registeredServer(transport string, tail []ast.Stmt) bool {
	if len(tail) != 2 {
		return false
	}
	call, ok := tail[0].(*ast.ExprStmt)
	ret, returns := tail[1].(*ast.ReturnStmt)
	if !ok || !returns || len(ret.Results) != 1 || types.ExprString(ret.Results[0]) != "srv" {
		return false
	}
	expr := types.ExprString(call.X)
	if transport == "grpc" {
		// Older layouts use the checked registrar's default validation
		// and policy chain when the variadic argument is omitted.
		return expr == "registrar.RegisterGRPC(srv, chain...)" || expr == "registrar.RegisterGRPC(srv)"
	}
	return expr == "registrar.RegisterHTTP(srv)"
}

// Recheck stock adapters in memory. The actual authorization behavior and
// policy metadata are observed separately, before this integrity check.
func checkAdapters(project *os.Root, gen *protogen.Plugin, opts codegen.Options) error {
	compare := func(name string, code []byte) error {
		actual, err := project.ReadFile(name)
		if err != nil {
			return err
		}
		if line := bindingDifference(code, actual); line != 0 {
			return fmt.Errorf("%s:%d: differs from the verified built-in Go adapter", name, line)
		}
		return nil
	}
	if err := sfpolicy.Generate(gen); err != nil {
		return err
	}
	response := gen.Response()
	if response.GetError() != "" {
		return fmt.Errorf("policy adapter: %s", response.GetError())
	}
	for _, f := range response.File {
		path, err := filepath.Localize(f.GetName())
		if err != nil {
			return err
		}
		if err = compare(filepath.Join("api", path), []byte(f.GetContent())); err != nil {
			return err
		}
	}
	model, err := codegen.ParsePlugin(opts, gen)
	if err != nil {
		return err
	}
	// A bound application passes assets and its business port to NewWebOptions.
	// Derive that signature from the same binding input as RenderGo.
	if err := model.LoadBindings(project.Name()); err != nil {
		return err
	}
	// The stock registrar also contains optional go:embed declarations.
	// Mirror the materialized layout without reading its web assets.
	exists := func(name string) bool {
		info, err := project.Stat(filepath.Join("internal", "server", name))
		return err == nil && !info.IsDir()
	}
	model.HasWebIndex = exists("index.html")
	model.HasWebDist = exists("webdist/index.html")
	parts := []string{"validator", "register"}
	if model.HasStreams() {
		parts = append(parts, "streams")
	}
	if model.HasConnectRoutes() {
		parts = append(parts, "connect")
	}
	for _, name := range parts {
		tmpl := name
		if name == "register" {
			tmpl = "server_register"
		}
		src, err := codegen.RenderTemplate("", tmpl+".go.tmpl", model)
		if err != nil {
			return err
		}
		want, err := format.Source(src)
		if err != nil {
			return err
		}
		if err = compare(filepath.Join("internal", "server", name+"_gen.go"), want); err != nil {
			return err
		}
	}
	return nil
}
