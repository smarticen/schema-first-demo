// Package gosource translates a closed subset of active Go function bodies
// into total Lean terms. Go's package loader, type checker and this adapter
// are part of the trusted translation boundary.
package gosource

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/constant"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// Binding names a package-level function and a production caller in the
// same package. A method caller uses T.Method for either receiver shape.
// Use pins gofmt syntax for the if condition, assignment or return.
type Binding struct{ Function, Caller, Use string }

// Function includes the exact files used for parsing and type checking.
// Body uses positional binders x0, x1, ... in Go parameter order.
type Function struct {
	Name, File, CallerFile, Body, Result string
	Params                               []string
	Source, CallerSource                 []byte
}

func identifier(name string) bool {
	if name == "_" || name == "init" || !token.IsIdentifier(name) {
		return false
	}
	for _, c := range name {
		if c > 127 {
			return false
		}
	}
	return true
}

func validate(pkg string, bindings []Binding) error {
	if !fs.ValidPath(pkg) || strings.ContainsAny(pkg, "\\:") || strings.Contains(pkg, "...") {
		return fmt.Errorf("expected one module-relative package path, got %q", pkg)
	}
	if len(bindings) == 0 {
		return fmt.Errorf("no function bindings")
	}
	seen := make(map[string]bool)
	for _, b := range bindings {
		first, last, method := strings.Cut(b.Caller, ".")
		if !identifier(b.Function) || !identifier(first) || method && !identifier(last) || b.Function == b.Caller || strings.TrimSpace(b.Use) == "" {
			return fmt.Errorf("invalid function, caller or missing use in binding %q from %q", b.Function, b.Caller)
		}
		if seen[b.Function] {
			return fmt.Errorf("duplicate function binding %q", b.Function)
		}
		seen[b.Function] = true
	}
	return nil
}

// Extract loads only non-test files selected by the caller's Go build
// environment. Capturing bytes in ParseFile avoids a second filesystem read,
// and physical filenames ignore //line directives.
func Extract(ctx context.Context, dir string, env []string, pkg string, bindings []Binding) ([]Function, error) {
	if err := validate(pkg, bindings); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var sources sync.Map
	cfg := &packages.Config{
		Context: ctx, Dir: root, Env: env,
		Mode: packages.LoadSyntax | packages.NeedModule,
		ParseFile: func(fset *token.FileSet, path string, src []byte) (*ast.File, error) {
			sources.Store(path, src)
			return parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
		},
	}
	loaded, err := packages.Load(cfg, "./"+pkg)
	if err != nil {
		return nil, fmt.Errorf("load package %q: %w", pkg, err)
	}
	if len(loaded) != 1 {
		return nil, fmt.Errorf("expected one active package %q, found %d", pkg, len(loaded))
	}
	p := loaded[0]
	if len(p.Errors) != 0 {
		return nil, fmt.Errorf("type check package %q: %v", pkg, p.Errors[0])
	}
	if p.IllTyped || p.Module == nil || filepath.Clean(p.Module.Dir) != root || len(p.Syntax) == 0 {
		return nil, fmt.Errorf("expected a well-typed package %q in the selected module", pkg)
	}
	program, units := ssautil.Packages(loaded, ssa.BuildSerially)
	units[0].Build()
	decls := declarations(p)
	var result []Function
	for _, b := range bindings {
		fn, caller := decls[b.Function], decls[b.Caller]
		if fn == nil || caller == nil || fn.Body == nil || caller.Body == nil {
			return nil, fmt.Errorf("missing active definition of %s or caller %s", b.Function, b.Caller)
		}
		callee := p.TypesInfo.Defs[fn.Name].(*types.Func)
		entry := program.FuncValue(p.TypesInfo.Defs[caller.Name].(*types.Func))
		position, err := usePosition(p, caller, callee, b)
		if err != nil {
			return nil, err
		}
		if !called(entry, position) {
			return nil, fmt.Errorf("%s must call %s and use its result", b.Caller, b.Function)
		}
		f, err := translate(fn, p.TypesInfo)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", b.Function, err)
		}
		f.File, f.Source, err = snapshot(root, pkg, p.Fset.File(fn.Pos()).Name(), &sources)
		if err != nil {
			return nil, err
		}
		f.CallerFile, f.CallerSource, err = snapshot(root, pkg, p.Fset.File(caller.Pos()).Name(), &sources)
		if err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, nil
}

func snapshot(root, pkg, filename string, sources *sync.Map) (string, []byte, error) {
	file := filepath.Join(root, filepath.FromSlash(pkg), filepath.Base(filename))
	physical, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", nil, err
	}
	raw, ok := sources.Load(filename)
	stat, err := os.Lstat(file)
	if file != filename || physical != file || !ok || err != nil || !stat.Mode().IsRegular() ||
		!strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
		return "", nil, fmt.Errorf("expected a production Go file in %q, got %s", pkg, filename)
	}
	return filepath.ToSlash(filepath.Join(pkg, filepath.Base(file))), raw.([]byte), nil
}

func declarations(p *packages.Package) map[string]*ast.FuncDecl {
	decls := map[string]*ast.FuncDecl{}
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !identifier(fn.Name.Name) {
				continue
			}
			name := fn.Name.Name
			if fn.Recv != nil {
				t := p.TypesInfo.Defs[fn.Name].(*types.Func).Signature().Recv().Type()
				if ptr, ok := t.(*types.Pointer); ok {
					t = ptr.Elem()
				}
				named, ok := types.Unalias(t).(*types.Named)
				if !ok {
					continue
				}
				name = named.Obj().Name() + "." + name
			}
			decls[name] = fn
		}
	}
	return decls
}

// Pin the whole consuming expression including argument order and polarity.
// Object identity matters: a shadowed name can have exactly the same spelling.
func usePosition(p *packages.Package, caller *ast.FuncDecl, callee *types.Func, b Binding) (token.Pos, error) {
	var position token.Pos
	var use ast.Node
	var count int
	ast.PreorderStack(caller.Body, nil, func(n ast.Node, stack []ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := ast.Unparen(call.Fun).(*ast.Ident)
		if !ok || id.Name != b.Function {
			return true
		}
		count++
		if p.TypesInfo.Uses[id] != callee {
			return false
		}
		position = call.Lparen
		for i := len(stack) - 1; i >= 0; i-- {
			switch stmt := stack[i].(type) {
			case *ast.IfStmt:
				use = stmt.Cond
			case *ast.AssignStmt:
				if len(stmt.Lhs) == 1 && types.ExprString(ast.Unparen(stmt.Lhs[0])) != "_" {
					use = stmt
				}
			case *ast.ReturnStmt:
				use = stmt
			case ast.Stmt:
				return false
			default:
				continue
			}
			break
		}
		return true
	})
	if count != 1 || use == nil {
		return token.NoPos, fmt.Errorf("%s needs exactly one direct, consumed call of %s", b.Caller, b.Function)
	}
	var got bytes.Buffer
	if err := format.Node(&got, p.Fset, use); err != nil {
		return token.NoPos, err
	}
	if got.String() != b.Use {
		return token.NoPos, fmt.Errorf("%s use of %s differs: expected %q, got %q", b.Caller, b.Function, b.Use, got.String())
	}
	return position, nil
}

// Go's SSA preserves both successors for constant conditions such as
// "if false". Ignore impossible blocks for both calls and consumers.
func reachable(fn *ssa.Function) map[*ssa.BasicBlock]bool {
	seen := map[*ssa.BasicBlock]bool{}
	work := []*ssa.BasicBlock{fn.Blocks[0]}
	for len(work) > 0 {
		block := work[0]
		work = work[1:]
		if seen[block] {
			continue
		}
		seen[block] = true
		next := block.Succs
		if branch, ok := block.Instrs[len(block.Instrs)-1].(*ssa.If); ok {
			if cond, ok := branch.Cond.(*ssa.Const); ok {
				if constant.BoolVal(cond.Value) {
					next = next[:1]
				} else {
					next = next[1:]
				}
			}
		}
		work = append(work, next...)
	}
	return seen
}

// Follow local data flow to a consumer, rather than counting discarded
// intermediate expressions as uses.
func consumed(value ssa.Value, live map[*ssa.BasicBlock]bool, seen map[ssa.Value]bool) bool {
	if seen[value] {
		return false
	}
	seen[value] = true
	for _, ref := range *value.Referrers() {
		if !live[ref.Block()] {
			continue
		}
		dependent, ok := ref.(ssa.Value)
		if _, called := ref.(*ssa.Call); called || !ok || consumed(dependent, live, seen) {
			return true
		}
	}
	return false
}

// Check that the call has a live SSA use. This local check does not
// establish reachability of the caller from any particular entry point.
func called(fn *ssa.Function, position token.Pos) bool {
	if fn == nil || len(fn.Blocks) == 0 {
		return false
	}
	live := reachable(fn)
	for block := range live {
		for _, inst := range block.Instrs {
			call, ok := inst.(*ssa.Call)
			if !ok {
				continue
			}
			if position == call.Pos() && consumed(call, live, map[ssa.Value]bool{}) {
				return true
			}
			// Include a closure passed directly to a live call (e.g. an
			// inline transaction callback). Its invocation is not inferred.
			for _, arg := range call.Call.Args {
				if closure, ok := arg.(*ssa.MakeClosure); ok {
					arg = closure.Fn
				}
				nested, ok := arg.(*ssa.Function)
				if ok && nested.Parent() == fn && called(nested, position) {
					return true
				}
			}
		}
	}
	return false
}
