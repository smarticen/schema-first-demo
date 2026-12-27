// Package conformance inspects an already generated application. It never
// repairs, regenerates or loads a certificate from the directory under test.
package conformance

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Inspect the constructor itself. A correct topology.json or a comment
// naming the intended stage is not evidence of the actual callback edge.
func GoRoutes(root string, opts codegen.Options, fds *descriptorpb.FileDescriptorSet, source *semantics.Source) ([]semantics.Route, error) {
	name := filepath.Join(root, "internal", "biz", "arch_runtime_gen.go")
	raw, err := os.ReadFile(name)
	absent := os.IsNotExist(err)
	if !absent && err != nil {
		return nil, err
	}
	var file ast.File
	if !absent {
		parsed, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		file = *parsed
	}
	inputs, mappings := opts.DescriptorInputs(fds)
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: inputs, ProtoFile: proto.CloneOf(fds).File, Parameter: proto.String(strings.Join(mappings, ",")),
	})
	if err != nil {
		return nil, err
	}
	names := goMessageNames(&file, gen)
	var observed []semantics.Route
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(fn.Name.Name, "New") || !strings.HasSuffix(fn.Name.Name, "LocalPipeline") {
			continue
		}
		route, err := readConstructor(fn, names)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
		}
		observed = append(observed, route)
	}
	slices.SortFunc(observed, func(a, b semantics.Route) int { return cmp.Compare(a.Entry, b.Entry) })
	if err := semantics.CompareRoutes(source.Routes, observed); err != nil {
		return nil, fmt.Errorf("generated Go routes: %w", err)
	}
	// The observed rows describe calls into the audited runtime. Also
	// reject changed helper implementations (e.g. capacity vs capacity-1),
	// including a template override with an unverified execution model.
	opts.GoOnly = true
	model, err := codegen.ParsePlugin(opts, gen)
	if err != nil {
		return nil, err
	}
	if !model.HasArchRuntime() {
		if !absent {
			return nil, fmt.Errorf("unexpected Go runtime %s", name)
		}
		return nil, nil
	}
	if err := model.LoadBindings(root); err != nil {
		return nil, err
	}
	for _, part := range []string{"arch_runtime", "arch_lifecycle"} {
		want, err := codegen.RenderTemplate("", part+".go.tmpl", model)
		if err != nil {
			return nil, err
		}
		want, err = format.Source(want)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(filepath.Dir(name), part+"_gen.go")
		got, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(want, got) {
			return nil, fmt.Errorf("%s differs from the checked built-in Go runtime", path)
		}
	}
	return observed, nil
}

func goMessageNames(file *ast.File, gen *protogen.Plugin) map[string]string {
	aliases := map[protogen.GoImportPath]string{}
	for _, imp := range file.Imports {
		if imp.Name != nil {
			path, _ := strconv.Unquote(imp.Path.Value)
			aliases[protogen.GoImportPath(path)] = imp.Name.Name
		}
	}
	names := map[string]string{}
	var visit func([]*protogen.Message)
	visit = func(messages []*protogen.Message) {
		for _, m := range messages {
			if m.Desc.IsMapEntry() {
				continue
			}
			if alias := aliases[m.GoIdent.GoImportPath]; alias != "" {
				names["*"+alias+"."+m.GoIdent.GoName] = string(m.Desc.FullName())
			}
			visit(m.Messages)
		}
	}
	for _, f := range gen.Files {
		visit(f.Messages)
	}
	return names
}

func invocation(x ast.Expr, callee string, n int) []ast.Expr {
	call, ok := x.(*ast.CallExpr)
	if !ok || types.ExprString(call.Fun) != callee || len(call.Args) != n || call.Ellipsis.IsValid() {
		return nil
	}
	return call.Args
}

func assigned(stmt ast.Stmt, lhs string) ast.Expr {
	a, ok := stmt.(*ast.AssignStmt)
	if !ok || a.Tok != token.DEFINE || len(a.Lhs) != 1 || len(a.Rhs) != 1 || types.ExprString(a.Lhs[0]) != lhs {
		return nil
	}
	return a.Rhs[0]
}

func number(x ast.Expr) uint32 {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0
	}
	n, err := strconv.ParseUint(lit.Value, 10, 31)
	if err != nil {
		return 0
	}
	return uint32(n)
}

func readConstructor(fn *ast.FuncDecl, typesByName map[string]string) (semantics.Route, error) {
	var route semantics.Route
	params := fn.Type.Params.List
	if fn.Body == nil || len(params) < 2 || len(fn.Body.List) != 3 {
		return route, fmt.Errorf("invalid pipeline constructor")
	}
	create := invocation(assigned(fn.Body.List[0], "p"), "newLocalPipeline", 2)
	if create == nil {
		return route, fmt.Errorf("missing pipeline entry")
	}
	capacity := number(create[0])
	build, ok := create[1].(*ast.FuncLit)
	if !ok || len(build.Body.List) != len(params) {
		return route, fmt.Errorf("incomplete pipeline wiring")
	}
	for i, arg := range params {
		input, output, err := stepSignature(i, arg, typesByName)
		if err != nil {
			return route, err
		}
		stage, next, err := stepCall(i, build.Body.List[i], i == len(params)-1)
		if err != nil {
			return route, err
		}
		stage.Input, stage.Output, stage.Capacity = input, output, capacity
		if capacity == 0 || stage.Parallelism == 0 {
			return route, fmt.Errorf("step %d: invalid incoming capacity or parallelism", i)
		}
		if i == 0 {
			route.Entry = stage.Service
		}
		route.Stages = append(route.Stages, stage)
		capacity = next
	}
	return route, nil
}

func stepSignature(i int, field *ast.Field, names map[string]string) (string, string, error) {
	fn, ok := field.Type.(*ast.FuncType)
	if !ok || len(field.Names) != 1 || field.Names[0].Name != fmt.Sprintf("step%d", i) || len(fn.Params.List) != 2 || fn.Results == nil || len(fn.Results.List) != 2 ||
		types.ExprString(fn.Params.List[0].Type) != "context.Context" || types.ExprString(fn.Results.List[1].Type) != "error" {
		return "", "", fmt.Errorf("invalid signature of step %d", i)
	}
	in, out := names[types.ExprString(fn.Params.List[1].Type)], names[types.ExprString(fn.Results.List[0].Type)]
	if in == "" || out == "" {
		return "", "", fmt.Errorf("unknown Protobuf type at step %d", i)
	}
	return in, out, nil
}

func stepCall(i int, stmt ast.Stmt, last bool) (semantics.Stage, uint32, error) {
	var stage semantics.Stage
	var next uint32
	var handler ast.Expr
	link := fmt.Sprintf("link%d", i)
	if last {
		x, ok := stmt.(*ast.ExprStmt)
		if !ok {
			return stage, 0, fmt.Errorf("missing terminal step")
		}
		args := invocation(x.X, link+".finish", 3)
		if args == nil || types.ExprString(args[2]) != "done" {
			return stage, 0, fmt.Errorf("invalid terminal edge %s", link)
		}
		stage.Parallelism, handler = number(args[0]), args[1]
	} else {
		args := invocation(assigned(stmt, fmt.Sprintf("link%d", i+1)), "pipelineNext", 4)
		if args == nil || types.ExprString(args[0]) != link {
			return stage, 0, fmt.Errorf("invalid link at step %d", i)
		}
		stage.Parallelism, next, handler = number(args[1]), number(args[2]), args[3]
	}
	args := invocation(handler, "checkedPipelineStep", 2)
	if args == nil || types.ExprString(args[1]) != fmt.Sprintf("step%d", i) {
		return stage, 0, fmt.Errorf("wrong callback or missing validation at step %d", i)
	}
	var err error
	stage.Service, err = strconv.Unquote(types.ExprString(args[0]))
	if err != nil || stage.Service == "" {
		return stage, 0, fmt.Errorf("invalid kernel identity at step %d", i)
	}
	return stage, next, nil
}
