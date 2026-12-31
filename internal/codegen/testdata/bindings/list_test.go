package data

import (
	"reflect"
	"strings"
	"testing"

	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
	expr "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
)

type statement struct {
	query string
	args  []any
}

func list(dialect, ctx, tenant string) (*statement, error) {
	var r struct{ data struct{ dialect string } }
	r.data.dialect = dialect
	biz := struct{ VisibleBooks func(string) string }{func(s string) string { return s }}
	db := struct{ VisibleBooks string }{"SELECT id FROM books WHERE reader_id = $1 AND flags ? 'visible'"}
	bookAIPColumns := map[string]aipColumnSpec{"published": {Column: "published", Kind: aipColBool}}
	options := struct {
		ScopeValue    string
		Limit, Offset int
		Filter        filtering.Filter
		OrderBy       ordering.OrderBy
	}{ScopeValue: tenant, Limit: 30, Offset: 7}
	options.Filter.CheckedExpr = &expr.CheckedExpr{Expr: &expr.Expr{
		ExprKind: &expr.Expr_IdentExpr{IdentExpr: &expr.Expr_Ident{Name: "published"}},
	}}
	// generated query
	return &statement{query, args}, nil
}

func TestList(t *testing.T) {
	for _, tc := range []struct {
		actor, tenant, suffix string
		args                  []any
	}{
		{"alice", "north", "id IN (\nSELECT id FROM books WHERE reader_id = $1 AND flags ? 'visible'\n) AND tenant_id = $2 AND (published = $3) ORDER BY id ASC LIMIT $4 OFFSET $5", []any{"alice", "north", true, 30, 7}},
		{"", "north", "tenant_id = $1 AND (published = $2) ORDER BY id ASC LIMIT $3 OFFSET $4", []any{"north", true, 30, 7}},
		{"alice", "", "id IN (\nSELECT id FROM books WHERE reader_id = $1 AND flags ? 'visible'\n) AND (published = $2) ORDER BY id ASC LIMIT $3 OFFSET $4", []any{"alice", true, 30, 7}},
		{"", "", "(published = $1) ORDER BY id ASC LIMIT $2 OFFSET $3", []any{true, 30, 7}},
	} {
		for _, dialect := range []string{"postgres", "pgx"} {
			got, err := list(dialect, tc.actor, tc.tenant)
			if err != nil {
				t.Fatal(err)
			}
			want := " WHERE status = 1 AND " + tc.suffix
			if !strings.HasSuffix(got.query, want) || !reflect.DeepEqual(got.args, tc.args) {
				t.Errorf("%s: got %s %v, want suffix %s %v", dialect, got.query, got.args, want, tc.args)
			}
		}
	}
}
