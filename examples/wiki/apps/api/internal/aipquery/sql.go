// Safe, parameterized translator from go.einride.tech/aip filter/order ASTs to SQL.
package aipquery

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/errors"
	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
	expr "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
)

type ColumnKind int

const (
	ColString ColumnKind = iota
	ColBool
	ColInt
	ColFloat
	ColTimestamp
	ColUint64
)

type Column struct {
	Column                string
	Kind                  ColumnKind
	FilterOnly, OrderOnly bool
}

func BuildListSQL(
	dialect string,
	table string,
	selectCols []string,
	baseWhere []string,
	baseArgs []any,
	allowedCols map[string]Column,
	filter filtering.Filter,
	orderBy ordering.OrderBy,
	limit int,
	offset int,
) (string, []any, error) {
	b := &aipSQLBuilder{
		dialect: dialect,
		allowed: allowedCols,
		args:    append([]any(nil), baseArgs...),
	}
	whereParts := append([]string(nil), baseWhere...)
	if filter.CheckedExpr != nil && filter.CheckedExpr.GetExpr() != nil {
		clause, err := b.exprToSQL(filter.CheckedExpr.GetExpr())
		if err != nil {
			return "", nil, errors.BadRequest("INVALID_FILTER", err.Error())
		}
		if clause != "" {
			whereParts = append(whereParts, "("+clause+")")
		}
	}

	var sb strings.Builder
	sb.WriteString("SELECT ")
	sb.WriteString(strings.Join(selectCols, ", "))
	sb.WriteString(" FROM ")
	sb.WriteString(table)
	if len(whereParts) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(strings.Join(whereParts, " AND "))
	}

	var orderParts []string
	hasID := false
	for _, f := range orderBy.Fields {
		spec, ok := allowedCols[f.Path]
		if !ok || spec.FilterOnly {
			return "", nil, errors.BadRequest("INVALID_ORDER_BY", fmt.Sprintf("unsupported order_by field %q", f.Path))
		}
		dir := "ASC"
		if f.Desc {
			dir = "DESC"
		}
		if f.Path == "id" {
			hasID = true
		}
		// uint64 values retain their bits in a signed BIGINT. The high half
		// is negative in SQL, but both halves keep their internal order.
		if spec.Kind == ColUint64 {
			orderParts = append(orderParts, "("+spec.Column+" < 0) "+dir)
		}
		orderParts = append(orderParts, spec.Column+" "+dir)
	}
	if !hasID {
		orderParts = append(orderParts, "id ASC")
	}
	sb.WriteString(" ORDER BY ")
	sb.WriteString(strings.Join(orderParts, ", "))
	sb.WriteString(" LIMIT ")
	sb.WriteString(b.bind(limit))
	sb.WriteString(" OFFSET ")
	sb.WriteString(b.bind(offset))
	return sb.String(), b.args, nil
}

type aipSQLBuilder struct {
	dialect string
	allowed map[string]Column
	args    []any
}

func (b *aipSQLBuilder) bind(v any) string {
	b.args = append(b.args, v)
	return Placeholder(b.dialect, len(b.args))
}

// Placeholder returns the marker for a one-based parameter in a base predicate.
func Placeholder(dialect string, position int) string {
	if dialect == "postgres" || dialect == "pgx" {
		return fmt.Sprintf("$%d", position)
	}
	return "?"
}

func (b *aipSQLBuilder) exprToSQL(e *expr.Expr) (string, error) {
	if e == nil {
		return "", nil
	}
	switch k := e.ExprKind.(type) {
	case *expr.Expr_IdentExpr:
		spec, ok := b.allowed[k.IdentExpr.GetName()]
		if !ok || spec.OrderOnly {
			return "", fmt.Errorf("unsupported filter field %q", k.IdentExpr.GetName())
		}
		if spec.Kind != ColBool {
			return "", fmt.Errorf("field %q requires a comparison operator", k.IdentExpr.GetName())
		}
		if b.dialect == "sqlite" {
			return spec.Column + " = " + b.bind(1), nil
		}
		return spec.Column + " = " + b.bind(true), nil

	case *expr.Expr_CallExpr:
		fn := k.CallExpr.GetFunction()
		args := k.CallExpr.GetArgs()
		switch fn {
		case filtering.FunctionAnd:
			if len(args) != 2 {
				return "", fmt.Errorf("AND expects 2 args")
			}
			l, err := b.exprToSQL(args[0])
			if err != nil {
				return "", err
			}
			r, err := b.exprToSQL(args[1])
			if err != nil {
				return "", err
			}
			return "(" + l + " AND " + r + ")", nil

		case filtering.FunctionOr:
			if len(args) != 2 {
				return "", fmt.Errorf("OR expects 2 args")
			}
			l, err := b.exprToSQL(args[0])
			if err != nil {
				return "", err
			}
			r, err := b.exprToSQL(args[1])
			if err != nil {
				return "", err
			}
			return "(" + l + " OR " + r + ")", nil

		case filtering.FunctionNot:
			if len(args) != 1 {
				return "", fmt.Errorf("NOT expects 1 arg")
			}
			inner, err := b.exprToSQL(args[0])
			if err != nil {
				return "", err
			}
			return "(NOT (" + inner + "))", nil

		case filtering.FunctionEquals,
			filtering.FunctionNotEquals,
			filtering.FunctionLessThan,
			filtering.FunctionLessEquals,
			filtering.FunctionGreaterThan,
			filtering.FunctionGreaterEquals,
			filtering.FunctionHas:
			return b.compareExpr(fn, args)

		default:
			return "", fmt.Errorf("unsupported filter function %q", fn)
		}

	default:
		return "", fmt.Errorf("unsupported filter expression kind %T", e.ExprKind)
	}
}

func (b *aipSQLBuilder) compareExpr(fn string, args []*expr.Expr) (string, error) {
	if len(args) != 2 {
		return "", fmt.Errorf("operator %q expects 2 args", fn)
	}
	ident, ok := args[0].ExprKind.(*expr.Expr_IdentExpr)
	if !ok {
		return "", fmt.Errorf("left operand of %q must be a field identifier", fn)
	}
	spec, ok := b.allowed[ident.IdentExpr.GetName()]
	if !ok || spec.OrderOnly {
		return "", fmt.Errorf("unsupported filter field %q", ident.IdentExpr.GetName())
	}
	val, err := b.evalConst(args[1], spec.Kind)
	if err != nil {
		return "", err
	}
	if spec.Kind == ColUint64 {
		// The AIP parser admits signed int64 literals. A negative literal
		// must never alias an encoded value in the high half of uint64.
		if n, ok := val.(int64); !ok || n < 0 {
			return "", fmt.Errorf("uint64 filters require an integer from 0 to 9223372036854775807")
		}
	}
	if fn == filtering.FunctionHas {
		s, ok := val.(string)
		if !ok {
			return "", fmt.Errorf("has operator (:) requires a string value")
		}
		return spec.Column + " LIKE " + b.bind("%"+s+"%"), nil
	}
	var op string
	switch fn {
	case filtering.FunctionEquals:
		op = "="
	case filtering.FunctionNotEquals:
		op = "!="
	case filtering.FunctionLessThan:
		op = "<"
	case filtering.FunctionLessEquals:
		op = "<="
	case filtering.FunctionGreaterThan:
		op = ">"
	case filtering.FunctionGreaterEquals:
		op = ">="
	}
	clause := spec.Column + " " + op + " " + b.bind(val)
	if spec.Kind == ColUint64 {
		switch op {
		case "<", "<=":
			return "(" + spec.Column + " >= 0 AND " + clause + ")", nil
		case ">", ">=":
			return "(" + spec.Column + " < 0 OR " + clause + ")", nil
		}
	}
	return clause, nil
}

func (b *aipSQLBuilder) evalConst(e *expr.Expr, kind ColumnKind) (any, error) {
	switch k := e.ExprKind.(type) {
	case *expr.Expr_ConstExpr:
		switch c := k.ConstExpr.ConstantKind.(type) {
		case *expr.Constant_StringValue:
			if kind == ColTimestamp {
				t, err := time.Parse(time.RFC3339Nano, c.StringValue)
				if err != nil {
					t, err = time.Parse(time.RFC3339, c.StringValue)
					if err != nil {
						return nil, fmt.Errorf("invalid timestamp %q", c.StringValue)
					}
				}
				return t.UTC().Format(time.RFC3339Nano), nil
			}
			return c.StringValue, nil
		case *expr.Constant_BoolValue:
			if b.dialect == "sqlite" {
				if c.BoolValue {
					return 1, nil
				}
				return 0, nil
			}
			return c.BoolValue, nil
		case *expr.Constant_Int64Value:
			return c.Int64Value, nil
		case *expr.Constant_Uint64Value:
			return c.Uint64Value, nil
		case *expr.Constant_DoubleValue:
			return c.DoubleValue, nil
		default:
			return nil, fmt.Errorf("unsupported constant kind %T", k.ConstExpr.ConstantKind)
		}
	case *expr.Expr_CallExpr:
		if k.CallExpr.GetFunction() == filtering.FunctionTimestamp && len(k.CallExpr.GetArgs()) == 1 {
			return b.evalConst(k.CallExpr.GetArgs()[0], ColTimestamp)
		}
		return nil, fmt.Errorf("unsupported constant call %q", k.CallExpr.GetFunction())
	default:
		return nil, fmt.Errorf("right operand must be a constant, got %T", e.ExprKind)
	}
}
