// Package sftemplate is a generic template-driven protoc plugin (`sf _plugin template`).
// It parses protogen descriptors + application options into codegen.ProjectModel and renders
// any directory of Go *.tmpl files (expanding __service__ once per discovered service).
//
// Usage in buf.gen.yaml:
//   - local: ["sf", "_plugin", "template"]
//     out: gen/custom
//     strategy: all
//     opt:
//   - dir=./templates/custom
//   - go_module=example.com/myapp
//   - db=sqlite
package sftemplate

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Run executes the plugin over stdin/stdout via protogen.
func Run() error {
	return plugin.RunPortable(protogen.Options{ParamFunc: func(name, _ string) error {
		switch name {
		case "dir", "preset", "go_module", "db", "default_language", "data", "data_schema":
			return nil
		default:
			return fmt.Errorf("unknown template option %q", name)
		}
	}}, Generate)
}

// Generate renders all *.tmpl files under `dir` or a built-in `preset` into protogen output files.
func Generate(gen *protogen.Plugin) error {
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	params := parseParams(gen.Request.GetParameter())
	tmplDir := params["dir"]
	preset := params["preset"]
	dataPath := params["data"]
	dataSchema := params["data_schema"]
	if tmplDir == "" && preset == "" {
		return fmt.Errorf("sf _plugin template requires opt: dir=<template_dir> or preset=<%s>", strings.Join(codegen.DescriptorPresetNames(), "|"))
	}
	if tmplDir != "" && preset != "" {
		return fmt.Errorf("sf _plugin template accepts either dir or preset, not both")
	}
	if preset != "" {
		if err := codegen.ValidateDescriptorPreset(preset, dataPath != ""); err != nil {
			return fmt.Errorf("sf _plugin template: %w", err)
		}
	}
	if dataSchema != "" && dataPath == "" {
		return fmt.Errorf("sf _plugin template data_schema requires data")
	}
	goModule := params["go_module"]
	dbDialect := params["db"]
	switch dbDialect {
	case "":
		dbDialect = "sqlite"
	case "none", "sqlite", "mysql", "postgres":
	default:
		return fmt.Errorf("unknown database dialect %q", dbDialect)
	}

	var language v2.TargetLanguage
	switch params["default_language"] {
	case "", "go":
		language = v2.TargetLanguage_TARGET_LANGUAGE_GO
	case "typescript":
		language = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
	default:
		return fmt.Errorf("unknown default_language %q", params["default_language"])
	}
	model, err := prepare(codegen.Options{
		DefaultLanguage: language,
		GoModule:        goModule,
		DB:              dbDialect,
	}, gen)
	if err != nil {
		return err
	}

	if dataPath != "" {
		data, err := codegen.LoadCustomData("", dataPath, dataSchema)
		if err != nil {
			return err
		}
		model.Data = data
	}
	if preset != "" {
		return renderPreset(gen, preset, model)
	}

	return codegen.RenderTemplates(tmplDir, model, func(name string, body []byte) error {
		_, err := gen.NewGeneratedFile(name, "").Write(body)
		return err
	})
}

func renderPreset(gen *protogen.Plugin, preset string, model *codegen.ProjectModel) error {
	outName, body, err := codegen.RenderPreset(preset, model)
	if err != nil {
		return err
	}
	_, err = gen.NewGeneratedFile(outName, "").Write(body)
	return err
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

func prepare(opts codegen.Options, gen *protogen.Plugin) (*codegen.ProjectModel, error) {
	model, err := codegen.ParsePlugin(opts, gen)
	if err != nil {
		return nil, err
	}
	return model, plugin.ValidateProjection(gen, model.Arch, opts.DefaultLanguage)
}

// RenderCustom applies the template plugin to workspace-owned destinations.
func RenderCustom(root string, opts codegen.Options, fds *descriptorpb.FileDescriptorSet) error {
	if len(opts.Custom) == 0 {
		return nil
	}
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		return err
	}
	model, err := prepare(opts, gen)
	if err != nil {
		return err
	}
	return model.RenderCustom(root, opts.TemplateDir, opts.Custom)
}
