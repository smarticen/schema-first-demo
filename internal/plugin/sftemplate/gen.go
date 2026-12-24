// Package sftemplate is a generic template-driven protoc plugin (`sf _plugin template`).
// It parses protogen descriptors + sf.v1 options into codegen.ProjectModel and renders
// any directory of Go *.tmpl files (expanding __service__ once per discovered service).
//
// Usage in buf.gen.yaml:
//   - local: ["sf", "_plugin", "template"]
//     out: gen/custom
//     strategy: all
//     opt:
//       - dir=./templates/custom
//       - go_module=example.com/myapp
//       - db=sqlite
package sftemplate

import (
	"bytes"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"schema-first-demo/internal/codegen"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

// Run executes the plugin over stdin/stdout via protogen.
func Run() error {
	var runErr error
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		runErr = Generate(gen)
		return runErr
	})
	return runErr
}

// Generate renders all *.tmpl files under the `dir` plugin parameter into protogen output files.
func Generate(gen *protogen.Plugin) error {
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	params := parseParams(gen.Request.GetParameter())
	tmplDir := params["dir"]
	if tmplDir == "" {
		return fmt.Errorf("sf _plugin template requires opt: dir=<template_dir>")
	}
	goModule := params["go_module"]
	dbDialect := params["db"]
	if dbDialect == "" {
		dbDialect = "sqlite"
	}

	model, err := codegen.ParsePlugin(codegen.Options{
		GoModule: goModule,
		DB:       dbDialect,
	}, gen)
	if err != nil {
		return err
	}

	return filepath.WalkDir(tmplDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".tmpl") {
			return err
		}
		rel, err := filepath.Rel(tmplDir, p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		tmpl, err := template.New(rel).Funcs(codegen.TemplateFuncMap()).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse template %s: %w", rel, err)
		}
		outRelTmpl := strings.TrimSuffix(filepath.ToSlash(rel), ".tmpl")

		if strings.Contains(outRelTmpl, "__service__") {
			for _, svc := range model.Services {
				var buf bytes.Buffer
				ctx := struct {
					Project *codegen.ProjectModel
					Service *codegen.ServiceModel
					Dialect string
				}{Project: model, Service: svc, Dialect: dbDialect}
				if err := tmpl.Execute(&buf, ctx); err != nil {
					return fmt.Errorf("render %s for %s: %w", rel, svc.GoName, err)
				}
				outRel := strings.ReplaceAll(outRelTmpl, "__service__", svc.Slug)
				body, err := maybeFormatGo(outRel, buf.Bytes())
				if err != nil {
					return err
				}
				gf := gen.NewGeneratedFile(outRel, "")
				_, _ = gf.Write(body)
			}
			return nil
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, model); err != nil {
			return fmt.Errorf("render %s: %w", rel, err)
		}
		body, err := maybeFormatGo(outRelTmpl, buf.Bytes())
		if err != nil {
			return err
		}
		gf := gen.NewGeneratedFile(outRelTmpl, "")
		_, _ = gf.Write(body)
		return nil
	})
}

func maybeFormatGo(name string, src []byte) ([]byte, error) {
	if !strings.HasSuffix(name, ".go") {
		return src, nil
	}
	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("gofmt %s: %w", name, err)
	}
	return formatted, nil
}

func parseParams(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}
