package codegen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// syncMissingMethods inspects existing service & biz Go files with go/parser
// and creates non-destructive stub files only for newly added RPC methods.
func syncMissingMethods(root, overrideDir string, model *ProjectModel, svc *ServiceModel) error {
	svcDir := filepath.Join(root, "internal", "service")
	bizDir := filepath.Join(root, "internal", "biz")

	svcMethods, err := parseReceiverMethods(svcDir, svc.GoName)
	if err != nil {
		return err
	}
	bizMethods, err := parseReceiverMethods(bizDir, svc.Resource+"Usecase")
	if err != nil {
		return err
	}

	for _, m := range svc.Methods {
		if svcMethods[m.GoName] {
			continue
		}
		ctx := methodRenderCtx{Project: model, Service: svc, Method: m}
		stubPath := filepath.Join(svcDir, svc.Slug+"_"+toSnake(m.GoName)+".go")
		src, err := RenderTemplate(overrideDir, "stub_service.go.tmpl", ctx)
		if err != nil {
			return err
		}
		if _, err := createFormattedGoIfMissing(stubPath, src); err != nil {
			return err
		}
		if m.CRUDRole == "" && !bizMethods[m.GoName] {
			bizStubPath := filepath.Join(bizDir, svc.Slug+"_"+toSnake(m.GoName)+".go")
			bsrc, err := RenderTemplate(overrideDir, "stub_biz.go.tmpl", ctx)
			if err != nil {
				return err
			}
			if _, err := createFormattedGoIfMissing(bizStubPath, bsrc); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseReceiverMethods(dir, receiverName string) (map[string]bool, error) {
	found := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return found, nil
		}
		return nil, err
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			typ := fn.Recv.List[0].Type
			if star, ok := typ.(*ast.StarExpr); ok {
				typ = star.X
			}
			if id, ok := typ.(*ast.Ident); ok && id.Name == receiverName {
				found[fn.Name.Name] = true
			}
		}
	}
	return found, nil
}
