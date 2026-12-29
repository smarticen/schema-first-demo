package gosource

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Signed arguments embed into Int. Only order, equality and selection are
// admitted for these types, so machine overflow cannot affect their meaning.
// UInt64 addition instead uses Lean's wrapping machine operation.
func scalar(t types.Type) string {
	basic, ok := t.(*types.Basic)
	if !ok {
		return ""
	}
	switch basic.Kind() {
	case types.Bool, types.UntypedBool:
		return "Bool"
	case types.Int, types.Int32, types.Int64, types.UntypedInt:
		return "Int"
	case types.Uint64:
		return "UInt64"
	case types.String, types.UntypedString:
		return "String"
	}
	return ""
}

type translator struct {
	info   *types.Info
	params map[types.Object]string
}

func translate(fn *ast.FuncDecl, info *types.Info) (Function, error) {
	f := Function{Name: fn.Name.Name}
	sig := info.Defs[fn.Name].(*types.Func).Signature()
	if sig.Recv() != nil || sig.Variadic() || sig.TypeParams().Len() != 0 || sig.Results().Len() != 1 ||
		sig.Results().At(0).Name() != "" || sig.Params().Len() == 0 {
		return f, fmt.Errorf("expected a non-generic pure function with named inputs and one unnamed result")
	}
	t := translator{info, map[types.Object]string{}}
	for p := range sig.Params().Variables() {
		kind := scalar(p.Type())
		if kind == "" || !identifier(p.Name()) || types.Universe.Lookup(p.Name()) != nil {
			return f, fmt.Errorf("unsupported parameter %s", p)
		}
		t.params[p] = "x" + strconv.Itoa(len(f.Params))
		f.Params = append(f.Params, kind)
	}
	f.Result = scalar(sig.Results().At(0).Type())
	if f.Result == "" {
		return f, fmt.Errorf("unsupported result type %s", sig.Results().At(0).Type())
	}
	body, err := t.block(fn.Body.List)
	f.Body = body
	return f, err
}

// All paths must return. No assignments, effects, local declarations or
// ignored statements are permissible, even in statically dead branches.
func (t translator) block(stmts []ast.Stmt) (string, error) {
	if len(stmts) == 0 {
		return "", fmt.Errorf("expected explicit return")
	}
	switch s := stmts[0].(type) {
	case *ast.ReturnStmt:
		if len(stmts) == 1 && len(s.Results) == 1 {
			return t.expr(s.Results[0])
		}
	case *ast.IfStmt:
		if s.Init != nil || s.Else != nil {
			return "", fmt.Errorf("expected if guard without initializer or else")
		}
		test, err := t.expr(s.Cond)
		if err != nil {
			return "", err
		}
		yes, err := t.block(s.Body.List)
		if err != nil {
			return "", err
		}
		no, err := t.block(stmts[1:])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(if %s then %s else %s)", test, yes, no), nil
	}
	return "", fmt.Errorf("unsupported statement or unreachable code after %T", stmts[0])
}

func (t translator) expr(expr ast.Expr) (string, error) {
	expr = ast.Unparen(expr)
	kind := scalar(t.info.TypeOf(expr))
	switch e := expr.(type) {
	case *ast.Ident:
		object := t.info.Uses[e]
		if x, ok := t.params[object]; ok {
			return x, nil
		}
		if object == types.Universe.Lookup("true") || object == types.Universe.Lookup("false") {
			return e.Name, nil
		}
	case *ast.BasicLit:
		value := t.info.Types[e].Value
		if e.Kind == token.STRING && kind == "String" {
			return stringLiteral(constant.StringVal(value))
		}
		if e.Kind == token.INT && (kind == "Int" || kind == "UInt64") {
			return fmt.Sprintf("(%s : %s)", value.ExactString(), kind), nil
		}
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			x, err := t.expr(e.X)
			return "(!" + x + ")", err
		}
		if lit, ok := ast.Unparen(e.X).(*ast.BasicLit); ok && lit.Kind == token.INT && e.Op == token.SUB && kind == "Int" {
			return fmt.Sprintf("(%s : Int)", t.info.Types[e].Value.ExactString()), nil
		}
	case *ast.BinaryExpr:
		return t.binary(e)
	case *ast.CallExpr:
		id, ok := ast.Unparen(e.Fun).(*ast.Ident)
		if ok && t.info.Uses[id] == types.Universe.Lookup("min") && len(e.Args) == 2 && (kind == "Int" || kind == "UInt64") {
			x, err := t.expr(e.Args[0])
			if err != nil {
				return "", err
			}
			y, err := t.expr(e.Args[1])
			if err != nil {
				return "", err
			}
			// min on untyped constants is evaluated before contextual
			// conversion. An unselected operand may even exceed MaxUint64.
			// Preserve the type checker's exact result, after checking both
			// operands against the supported syntax.
			if v := t.info.Types[e].Value; v != nil && kind == "UInt64" {
				return fmt.Sprintf("(%s : UInt64)", v.ExactString()), nil
			}
			return fmt.Sprintf("(min %s %s)", x, y), nil
		}
	}
	return "", fmt.Errorf("unsupported expression %T at position %d", expr, expr.Pos())
}

func (t translator) binary(e *ast.BinaryExpr) (string, error) {
	x, err := t.expr(e.X)
	if err != nil {
		return "", err
	}
	y, err := t.expr(e.Y)
	if err != nil {
		return "", err
	}
	kind := scalar(t.info.TypeOf(e.X))
	switch e.Op {
	case token.EQL, token.NEQ, token.LAND, token.LOR:
		return fmt.Sprintf("(%s %s %s)", x, e.Op, y), nil
	case token.ADD:
		if kind == "UInt64" {
			return fmt.Sprintf("(%s + %s)", x, y), nil
		}
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
		if kind == "Int" || kind == "UInt64" {
			return fmt.Sprintf("(decide (%s %s %s))", x, e.Op, y), nil
		}
	}
	return "", fmt.Errorf("unsupported operator %q on %s", e.Op, t.info.TypeOf(e.X))
}

// Equality on valid UTF-8 strings is byte-exact. Keep non-printable and
// non-ASCII characters out of the generated syntax.
func stringLiteral(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("expected a valid UTF-8 string constant")
	}
	for _, r := range s {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			var codes []string
			for _, ch := range s {
				codes = append(codes, strconv.Itoa(int(ch)))
			}
			return "(String.ofList (List.map Char.ofNat [" + strings.Join(codes, ",") + "]))", nil
		}
	}
	return strconv.Quote(s), nil
}
