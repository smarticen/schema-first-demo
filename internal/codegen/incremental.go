package codegen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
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

	statePath := filepath.Join(root, ".sf", "stubs", svc.Slug+".json")
	tracked, err := refreshStubs(statePath, root, overrideDir, model, svc)
	if err != nil {
		return err
	}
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
		src, err := RenderTemplate(overrideDir, "go/stub_service.go.tmpl", ctx)
		if err != nil {
			return err
		}
		if err := tracked.create(stubPath, m.GoName, "service", src); err != nil {
			return err
		}
		if m.CRUDRole == "" && !bizMethods[m.GoName] {
			bizStubPath := filepath.Join(bizDir, svc.Slug+"_"+toSnake(m.GoName)+".go")
			bsrc, err := RenderTemplate(overrideDir, "go/stub_biz.go.tmpl", ctx)
			if err != nil {
				return err
			}
			if err := tracked.create(bizStubPath, m.GoName, "biz", bsrc); err != nil {
				return err
			}
		}
	}
	return tracked.save(statePath)
}

type stubState map[string]string

func (state stubState) create(path, method, layer string, src []byte) error {
	created, err := createFormattedGoIfMissing(path, src)
	if err != nil || !created {
		return err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	state[layer+"/"+method] = fmt.Sprintf("%x", sha256.Sum256(body))
	return nil
}
func (state stubState) save(path string) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(path)
	if os.IsNotExist(err) && len(state) == 0 || bytes.Equal(previous, raw) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0644)
}
func refreshStubs(path, root, overrideDir string, model *ProjectModel, svc *ServiceModel) (stubState, error) {
	state := stubState{}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	methods := map[string]*MethodModel{}
	for _, method := range svc.Methods {
		methods[method.GoName] = method
	}
	for key, digest := range state {
		layer, name, _ := strings.Cut(key, "/")
		if (layer != "service" && layer != "biz") || !token.IsIdentifier(name) {
			return nil, fmt.Errorf("invalid stub key %q", key)
		}
		file := filepath.Join(root, "internal", layer, svc.Slug+"_"+toSnake(name)+".go")
		body, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(body)) != digest {
			delete(state, key)
			continue
		}
		method := methods[name]
		if method == nil {
			if err := os.Remove(file); err != nil {
				return nil, err
			}
			delete(state, key)
			continue
		}
		source, err := RenderTemplate(overrideDir, "go/stub_"+layer+".go.tmpl", methodRenderCtx{Project: model, Service: svc, Method: method})
		if err != nil {
			return nil, err
		}
		formatted, err := format.Source(source)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(body, formatted) {
			if err := os.WriteFile(file, formatted, 0644); err != nil {
				return nil, err
			}
			state[key] = fmt.Sprintf("%x", sha256.Sum256(formatted))
		}
	}
	return state, nil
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
