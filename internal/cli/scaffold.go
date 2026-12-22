package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func Scaffold(projectDir string) error {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}
	sfRoot := filepath.Join(absDir, cfg.Targets.Go.SFOut)
	bizRoot := filepath.Join(absDir, cfg.Targets.Go.BizDir)
	protoPrefix := cfg.GoModule + "/" + filepath.ToSlash(cfg.Targets.Go.ProtoOut)

	created := 0
	err = filepath.WalkDir(sfRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".sf.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		relDir, _ := filepath.Rel(sfRoot, filepath.Dir(p))
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || !strings.HasSuffix(ts.Name.Name, "Usecase") {
					continue
				}
				iface, ok := ts.Type.(*ast.InterfaceType)
				if !ok {
					continue
				}
				domain := strings.ToLower(strings.TrimSuffix(ts.Name.Name, "Usecase"))
				existing := collectExistingMethods(filepath.Join(bizRoot, domain))
				for _, m := range iface.Methods.List {
					if len(m.Names) == 0 || existing[m.Names[0].Name] {
						continue
					}
					if err := writeStub(bizRoot, domain, file.Name.Name, protoPrefix+"/"+filepath.ToSlash(relDir), m.Names[0].Name); err != nil {
						return err
					}
					created++
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("[%s] sf scaffold done: created %d stub(s)\n", cfg.Name, created)
	return nil
}

func collectExistingMethods(dir string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv != nil {
				out[fd.Name.Name] = true
			}
		}
	}
	return out
}

func writeStub(bizRoot, domain, sfPkg, protoImport, methodName string) error {
	dir := filepath.Join(bizRoot, domain)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, camelToSnake(methodName)+".go")
	if _, err := os.Stat(target); err == nil {
		return nil
	}
	content := fmt.Sprintf(`package %s

import (
	"context"
	"errors"

	pb "%s"
)

// %s was scaffolded by sf scaffold (sfPkg: %s).
func (b *Biz) %s(ctx context.Context, req *pb.%sRequest) (*pb.%sResponse, error) {
	return nil, errors.New("not implemented: %s")
}
`, domain, protoImport, methodName, sfPkg, methodName, methodName, methodName, methodName)
	fmt.Printf("[SCAFFOLD] created %s\n", target)
	return os.WriteFile(target, []byte(content), 0o644)
}

func camelToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}
