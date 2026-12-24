// Package lint enforces kratos-layout Clean Architecture import boundaries using Go's AST parser.
package lint

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Violation describes one forbidden cross-layer import.
type Violation struct {
	File   string
	Layer  string
	Import string
	Rule   string
}

func (v Violation) String() string {
	return fmt.Sprintf("[%s] %s imports %q (%s)", v.Layer, v.File, v.Import, v.Rule)
}

// CheckLayers validates internal/{service,biz,data} imports against kratos-layout boundaries:
//   - service must not import internal/data
//   - biz must not import internal/service or internal/data
//   - data must not import internal/service or api/ DTO packages
func CheckLayers(root, goModule string) ([]Violation, error) {
	rules := []struct {
		layer    string
		prefixes []string
		reason   string
	}{
		{
			layer:    "service",
			prefixes: []string{goModule + "/internal/data"},
			reason:   "service must depend on biz, never data",
		},
		{
			layer:    "biz",
			prefixes: []string{goModule + "/internal/service", goModule + "/internal/data"},
			reason:   "biz must remain independent of service and data",
		},
		{
			layer:    "data",
			prefixes: []string{goModule + "/internal/service", goModule + "/api/"},
			reason:   "data must not depend on service or api DTOs",
		},
	}

	var violations []Violation
	fset := token.NewFileSet()
	for _, r := range rules {
		dir := filepath.Join(root, "internal", r.layer)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
			if err != nil {
				return fmt.Errorf("parse %s: %w", p, err)
			}
			rel, _ := filepath.Rel(root, p)
			for _, imp := range f.Imports {
				val, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					continue
				}
				for _, prefix := range r.prefixes {
					if val == prefix || strings.HasPrefix(val, prefix+"/") || (strings.HasSuffix(prefix, "/") && strings.HasPrefix(val, prefix)) {
						violations = append(violations, Violation{
							File:   filepath.ToSlash(rel),
							Layer:  r.layer,
							Import: val,
							Rule:   r.reason,
						})
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return violations, nil
}
