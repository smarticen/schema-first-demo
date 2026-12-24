package codegen

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"schema-first-demo/templates"
)

// TemplateFuncMap exposes shared helpers to built-in, overridden, and custom templates.
func TemplateFuncMap() template.FuncMap {
	return template.FuncMap{
		"lower":           strings.ToLower,
		"upper":           strings.ToUpper,
		"upperSnake":      upperSnake,
		"pascal":          toPascal,
		"snake":           toSnake,
		"lowerFirst":      lowerFirst,
		"plural":          pluralize,
		"join":            strings.Join,
		"quote":           func(s string) string { return fmt.Sprintf("%q", s) },
		"quoteAll":        quoteAll,
		"sqlIDType":       sqlIDType,
		"sqlTimestampType": sqlTimestampType,
		"sqlIntType":      sqlIntType,
		"sqlColumnDef":    sqlColumnDefWithCustom,
		"sqlSelectCols":   sqlSelectColumns,
		"sqlPlaceholder":  sqlPlaceholder,
		"sqlToDomain":     sqlToDomainExpr,
		"domainToSQL":     domainToSQLExpr,
		"sampleBizValue":  sampleBizValue,
		"add":             func(a, b int) int { return a + b },
		"hasPolicyAny":    hasPolicyAny,
	}
}

func quoteAll(items []string) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

func sqlPlaceholder(dialect string, idx int) string {
	if dialect == "postgres" {
		return fmt.Sprintf("$%d", idx)
	}
	return "?"
}

func sqlColumnDefWithCustom(dialect string, f *FieldModel) string {
	def := sqlColumnDef(dialect, f)
	if f.SQLType != "" {
		def = f.SQLType + " NOT NULL"
	}
	if f.Unique {
		def += " UNIQUE"
	}
	return def
}

func hasPolicyAny(services []*ServiceModel) bool {
	for _, s := range services {
		if s.HasPolicy {
			return true
		}
	}
	return false
}

// RenderTemplate loads name from overrideDir if present, else from embedded templates/codegen/<name>.
func RenderTemplate(overrideDir, name string, data any) ([]byte, error) {
	var raw []byte
	var err error
	if overrideDir != "" {
		cand := filepath.Join(overrideDir, filepath.FromSlash(name))
		if b, readErr := os.ReadFile(cand); readErr == nil {
			raw = b
		}
	}
	if raw == nil {
		raw, err = fs.ReadFile(templates.FS, "codegen/"+name)
		if err != nil {
			return nil, fmt.Errorf("read template codegen/%s: %w", name, err)
		}
	}
	t, err := template.New(name).Funcs(TemplateFuncMap()).Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// RenderCustomDir renders all *.tmpl files in templateDir into outDir.
// Filenames containing "__service__" are expanded once per service with svc as template data.
// All other templates are rendered once with model as template data.
func RenderCustomDir(templateDir, outDir string, model *ProjectModel) error {
	return filepath.WalkDir(templateDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".tmpl") {
			return err
		}
		rel, err := filepath.Rel(templateDir, p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		tmpl, err := template.New(rel).Funcs(TemplateFuncMap()).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse custom template %s: %w", rel, err)
		}
		outRelTmpl := strings.TrimSuffix(filepath.ToSlash(rel), ".tmpl")

		if strings.Contains(outRelTmpl, "__service__") {
			for _, svc := range model.Services {
				var buf bytes.Buffer
				ctx := struct {
					Project *ProjectModel
					Service *ServiceModel
				}{Project: model, Service: svc}
				if err := tmpl.Execute(&buf, ctx); err != nil {
					return fmt.Errorf("render custom template %s for %s: %w", rel, svc.GoName, err)
				}
				body := buf.Bytes()
				outRel := strings.ReplaceAll(outRelTmpl, "__service__", svc.Slug)
				if strings.HasSuffix(outRel, ".go") {
					formatted, err := format.Source(body)
					if err != nil {
						return fmt.Errorf("gofmt %s: %w", outRel, err)
					}
					body = formatted
				}
				dst := filepath.Join(outDir, filepath.FromSlash(outRel))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(dst, body, 0o644); err != nil {
					return err
				}
			}
			return nil
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, model); err != nil {
			return fmt.Errorf("render custom template %s: %w", rel, err)
		}
		body := buf.Bytes()
		if strings.HasSuffix(outRelTmpl, ".go") {
			formatted, err := format.Source(body)
			if err != nil {
				return fmt.Errorf("gofmt %s: %w", outRelTmpl, err)
			}
			body = formatted
		}
		dst := filepath.Join(outDir, filepath.FromSlash(outRelTmpl))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, body, 0o644)
	})
}
