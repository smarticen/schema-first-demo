// Package lint enforces kratos-layout Clean Architecture import boundaries.
//
// LayerBoundaries is the canonical rule spec. It is rendered into golangci-lint
// depguard configuration (internal/quality) and also drives the zero-dependency
// AST checker used when golangci-lint is not installed.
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

// DenyRule forbids imports matching Prefix from one layer.
type DenyRule struct {
	Prefix string // module-relative import prefix, e.g. "/internal/data"
	Reason string
}

// LayerBoundary is one Clean Architecture import boundary.
type LayerBoundary struct {
	Name  string // depguard rule name, e.g. "service-no-data"
	Layer string // directory under internal/, e.g. "service"
	Deny  []DenyRule
}

// LayerBoundaries returns the canonical Clean Architecture import boundaries
// for a Go module. Both `sf lint` and golangci-lint depguard render from it.
func LayerBoundaries(goModule string) []LayerBoundary {
	return []LayerBoundary{
		{
			Name:  "service-no-data",
			Layer: "service",
			Deny: []DenyRule{
				{Prefix: "/internal/data", Reason: "service must depend on biz, never data"},
			},
		},
		{
			Name:  "biz-pure",
			Layer: "biz",
			Deny: []DenyRule{
				{Prefix: "/internal/service", Reason: "biz must remain independent of service"},
				{Prefix: "/internal/data", Reason: "biz must remain independent of data"},
			},
		},
		{
			Name:  "data-no-service-or-api",
			Layer: "data",
			Deny: []DenyRule{
				{Prefix: "/internal/service", Reason: "data must not depend on service"},
				{Prefix: "/api", Reason: "data must not depend on api DTO packages"},
			},
		},
	}
}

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
	var violations []Violation
	fset := token.NewFileSet()
	for _, boundary := range LayerBoundaries(goModule) {
		dir := filepath.Join(root, "internal", boundary.Layer)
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
				for _, deny := range boundary.Deny {
					prefix := goModule + deny.Prefix
					if val == prefix || strings.HasPrefix(val, prefix+"/") {
						violations = append(violations, Violation{
							File:   filepath.ToSlash(rel),
							Layer:  boundary.Layer,
							Import: val,
							Rule:   deny.Reason,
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
