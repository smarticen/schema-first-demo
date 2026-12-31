package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"io"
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
		"lower":            strings.ToLower,
		"upper":            strings.ToUpper,
		"upperSnake":       upperSnake,
		"pascal":           PascalName,
		"snake":            toSnake,
		"lowerFirst":       lowerFirst,
		"esMethod":         ESMethod,
		"plural":           PluralName,
		"join":             strings.Join,
		"quote":            func(s string) string { return fmt.Sprintf("%q", s) },
		"quoteAll":         quoteAll,
		"toJSON":           toJSONValue,
		"fail":             func(msg string) (string, error) { return "", fmt.Errorf("%s", msg) },
		"sqlIDType":        sqlIDType,
		"sqlTimestampType": sqlTimestampType,
		"sqlIntType":       sqlIntType,
		"sqlColumnDef":     sqlColumnDefWithCustom,
		"sqlSelectCols":    sqlSelectColumns,
		"sqlIdentifier":    sqlIdentifier,
		"sqlQueryCols":     sqlQueryColumns,
		"sqlPlaceholder":   sqlPlaceholder,
		"sqlToDomain":      sqlToDomainExpr,
		"domainToSQL":      domainToSQLExpr,
		"sampleBizValue":   sampleBizValue,
		"add":              func(a, b int) int { return a + b },
		"hasPolicyAny":     hasPolicyAny,
	}
}

func toJSONValue(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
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

// Both templates and their companions use the same target-relative path.
// Only a missing override falls back to the embedded source.
func readTemplate(overrideDir, name string) ([]byte, error) {
	if !fs.ValidPath(name) || !strings.Contains(name, "/") || strings.Contains(name, `\`) {
		return nil, fmt.Errorf("invalid template path %q", name)
	}
	if overrideDir != "" {
		f, err := os.OpenInRoot(overrideDir, filepath.FromSlash(name))
		if err == nil {
			defer f.Close()
			return io.ReadAll(f)
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return templates.ReadCodegen(name)
}

// TemplateChanged reports whether an override differs from the embedded template.
// Exporting an unmodified template must preserve automatic migration planning.
func TemplateChanged(overrideDir, name string) (bool, error) {
	source, err := readTemplate(overrideDir, name)
	if err != nil {
		return false, err
	}
	builtin, err := templates.ReadCodegen(name)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(source, builtin), nil
}

// RenderTemplate loads a target-relative path from the override or embedded tree.
func RenderTemplate(overrideDir, name string, data any) ([]byte, error) {
	raw, err := readTemplate(overrideDir, name)
	if err != nil {
		return nil, fmt.Errorf("read template %s: %w", name, err)
	}
	t, err := template.New(name).Funcs(TemplateFuncMap()).Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	// A block named after the companion .partial opts in to a separate
	// override. Existing whole-file overrides need no companion.
	if part := strings.TrimSuffix(name, ".tmpl") + ".partial"; t.Lookup(part) != nil {
		source, err := readTemplate(overrideDir, part)
		if err != nil {
			return nil, fmt.Errorf("read partial template %s: %w", part, err)
		}
		if _, err := t.New(part).Parse(string(source)); err != nil {
			return nil, fmt.Errorf("parse partial template %s: %w", part, err)
		}
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("execute template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// RenderCustomDir writes the same files that the standalone template plugin
// emits, rooted at outDir. A template cannot escape through a nested symlink.
func RenderCustomDir(templateDir, outDir string, model *ProjectModel) error {
	return renderCustomDir(templateDir, outDir, model, CustomTemplate{})
}

func renderCustomDir(templateDir, outDir string, model *ProjectModel, ct CustomTemplate) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(outDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return RenderTemplates(templateDir, model, func(name string, body []byte) error {
		// Only now have both the template path and service placeholders been resolved.
		if ct.SQLC {
			dest := filepath.Join(ct.Out, name)
			if sqlcOwnsOutput(dest) {
				return fmt.Errorf("output %q is reserved for sqlc", filepath.ToSlash(dest))
			}
		}
		path := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		return root.WriteFile(path, body, 0644)
	})
}

// RenderTemplates renders all *.tmpl files under dir, expanding __service__
// once per service and passing the project model to all other templates.
// Files ending in .partial are loaded into the shared template set before
// rendering and are not emitted. Both CLI and protoc use this implementation.
func RenderTemplates(dir string, model *ProjectModel, emit func(string, []byte) error) error {
	base := template.New("__base__").Funcs(TemplateFuncMap())
	var files []string
	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		switch {
		case strings.HasSuffix(entry.Name(), ".partial"):
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if _, err := base.New(filepath.ToSlash(rel)).Parse(string(raw)); err != nil {
				return fmt.Errorf("parse partial template %s: %w", rel, err)
			}
		case strings.HasSuffix(entry.Name(), ".tmpl"):
			files = append(files, path)
		}
		return nil
	}); err != nil {
		return err
	}
	seen := map[string]string{}
	for _, path := range files {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		t, err := base.Clone()
		if err != nil {
			return err
		}
		t, err = t.New(filepath.ToSlash(rel)).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse custom template %s: %w", rel, err)
		}
		out := strings.TrimSuffix(filepath.ToSlash(rel), ".tmpl")
		render := func(name string, data any) error {
			if !fs.ValidPath(name) || name == "." || !filepath.IsLocal(name) {
				return fmt.Errorf("invalid output path %q for %s", name, rel)
			}
			if prior, ok := seen[name]; ok {
				return fmt.Errorf("duplicate generated file %s from %s and %s", name, prior, rel)
			}
			seen[name] = rel
			var buf bytes.Buffer
			if err := t.Execute(&buf, data); err != nil {
				return fmt.Errorf("render %s for %s: %w", rel, name, err)
			}
			body := buf.Bytes()
			if strings.HasSuffix(name, ".go") {
				formatted, err := format.Source(body)
				if err != nil {
					return fmt.Errorf("gofmt %s: %w", name, err)
				}
				body = formatted
			}
			return emit(name, body)
		}
		if !strings.Contains(out, "__service__") {
			if err := render(out, model); err != nil {
				return err
			}
			continue
		}
		for _, svc := range model.Services {
			context := serviceRenderCtx{Project: model, Service: svc, Dialect: model.DB}
			if err := render(strings.ReplaceAll(out, "__service__", svc.Slug), context); err != nil {
				return err
			}
		}
	}
	return nil
}
