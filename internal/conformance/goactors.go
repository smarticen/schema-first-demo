package conformance

import (
	"cmp"
	"fmt"
	"go/ast"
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
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// GoWorkers observes concrete constructor arguments, including the actual key
// getter. The source identifies the covered services and resolves Go names,
// but supplies no queue default or partition field to the observation.
func GoWorkers(root string, opts codegen.Options, fds *descriptorpb.FileDescriptorSet, source *semantics.Source) ([]semantics.Worker, error) {
	expected, err := source.Actors()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "internal", "biz", "arch_runtime_gen.go")
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if os.IsNotExist(err) && len(expected) == 0 && len(source.Operators()) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	inputs, mappings := opts.DescriptorInputs(fds)
	gen, err := (protogen.Options{}).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: inputs, ProtoFile: proto.CloneOf(fds).File, Parameter: proto.String(strings.Join(mappings, ",")),
	})
	if err != nil {
		return nil, err
	}
	names := goMessageNames(file, gen)
	getters := stringGetters(gen)
	var observed []semantics.Worker
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(fn.Name.Name, "New") {
			continue
		}
		var box semantics.Worker
		switch {
		case strings.HasSuffix(fn.Name.Name, "Mailbox"):
			box, err = readMailbox(fn, names, getters)
		case strings.HasSuffix(fn.Name.Name, "CellStage"):
			box, err = readStage(fn, names)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
		}
		observed = append(observed, box)
	}
	slices.SortFunc(observed, func(a, b semantics.Worker) int { return cmp.Compare(a.Service, b.Service) })
	_, _, err = semantics.SplitWorkers(expected, source.Operators(), observed)
	return observed, err
}

// protogen handles reserved names, nested types and Open/Opaque getter names.
func stringGetters(gen *protogen.Plugin) map[string]string {
	getters := map[string]string{}
	var visit func([]*protogen.Message)
	visit = func(all []*protogen.Message) {
		for _, m := range all {
			for _, f := range m.Fields {
				if f.Desc.Kind() == protoreflect.StringKind && !f.Desc.IsList() && !f.Desc.IsMap() {
					get, _ := f.MethodName("Get")
					getters[string(m.Desc.FullName())+"."+get] = string(f.Desc.Name())
				}
			}
			visit(m.Messages)
		}
	}
	for _, f := range gen.Files {
		visit(f.Messages)
	}
	return getters
}

func readMailbox(fn *ast.FuncDecl, names, getters map[string]string) (semantics.Worker, error) {
	var w semantics.Worker
	if fn.Body == nil || len(fn.Body.List) != 2 || len(fn.Type.Params.List) != 1 {
		return w, fmt.Errorf("invalid typed mailbox")
	}
	param := fn.Type.Params.List[0]
	handler, ok := param.Type.(*ast.FuncType)
	if !ok || len(param.Names) != 1 || param.Names[0].Name != "handle" || len(handler.Params.List) != 3 || handler.Results == nil || len(handler.Results.List) != 2 ||
		types.ExprString(handler.Params.List[0].Type) != "context.Context" || types.ExprString(handler.Results.List[1].Type) != "error" {
		return w, fmt.Errorf("invalid actor kernel")
	}
	state := types.ExprString(handler.Params.List[1].Type)
	input := types.ExprString(handler.Params.List[2].Type)
	w.State, w.Input = names[state], names[input]
	if w.State == "" || w.Input == "" || types.ExprString(handler.Results.List[0].Type) != state {
		return w, fmt.Errorf("invalid actor state or command")
	}
	supervisor := invocation(assigned(fn.Body.List[0], "sup"), "newArchSupervisor", 3)
	ret, ok := fn.Body.List[1].(*ast.ReturnStmt)
	if supervisor == nil || !ok || len(ret.Results) != 1 {
		return w, fmt.Errorf("missing supervisor or mailbox")
	}
	w.Service, _ = strconv.Unquote(types.ExprString(supervisor[0]))
	args := invocation(ret.Results[0], "newActorMailbox", 7)
	if args == nil || w.Service == "" || types.ExprString(args[0]) != "sup" || types.ExprString(args[6]) != "handle" {
		return w, fmt.Errorf("invalid mailbox binding")
	}
	initial := invocation(args[4], "new", 1)
	if initial == nil || "*"+types.ExprString(initial[0]) != state {
		return w, fmt.Errorf("unexpected initial state")
	}
	w.Parallelism = 1 // The constructor binds exactly one serial handler per shard.
	w.Shards, w.Capacity = number(args[1]), number(args[2])
	drop := types.ExprString(args[3])
	if w.Shards == 0 || w.Capacity == 0 || (drop != "true" && drop != "false") {
		return w, fmt.Errorf("invalid shard count or mailbox policy")
	}
	w.Block = drop == "false"
	if types.ExprString(args[5]) != "nil" {
		get, ok := args[5].(*ast.SelectorExpr)
		if !ok || types.ExprString(ast.Unparen(get.X)) != input {
			return w, fmt.Errorf("partition getter on a different input")
		}
		w.KeyField = getters[w.Input+"."+get.Sel.Name]
		if w.KeyField == "" {
			return w, fmt.Errorf("unknown partition getter %s", get.Sel.Name)
		}
	}
	return w, nil
}

func readStage(fn *ast.FuncDecl, names map[string]string) (semantics.Worker, error) {
	var w semantics.Worker
	if fn.Body == nil || len(fn.Body.List) != 1 || len(fn.Type.Params.List) != 1 {
		return w, fmt.Errorf("invalid standalone stage")
	}
	param := fn.Type.Params.List[0]
	handler, ok := param.Type.(*ast.FuncType)
	if !ok || len(param.Names) != 1 || param.Names[0].Name != "handle" || len(handler.Params.List) != 2 ||
		types.ExprString(handler.Params.List[0].Type) != "context.Context" {
		return w, fmt.Errorf("invalid standalone kernel")
	}
	w.Input = names[types.ExprString(handler.Params.List[1].Type)]
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 || w.Input == "" {
		return w, fmt.Errorf("missing standalone stage command")
	}
	args := invocation(ret.Results[0], "newWorkerStage", 5)
	if args == nil || types.ExprString(args[4]) != "handle" {
		return w, fmt.Errorf("wrong standalone stage binding")
	}
	w.Service, _ = strconv.Unquote(types.ExprString(args[0]))
	w.Capacity, w.Parallelism, w.Shards = number(args[1]), number(args[2]), 1
	drop := types.ExprString(args[3])
	if w.Service == "" || w.Parallelism == 0 || w.Capacity == 0 || (drop != "true" && drop != "false") {
		return w, fmt.Errorf("invalid standalone worker arguments")
	}
	w.Block = drop == "false"
	return w, nil
}
