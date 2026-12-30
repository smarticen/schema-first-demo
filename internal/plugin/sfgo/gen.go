// Package sfgo emits the Go application layers of a Kratos project.
// In buf.gen.yaml use strategy: all, local: [sf, _plugin, go] and
// opt: go_module=example.com/app. Direct output is a fresh set of files.
// Use sf generate for incremental updates to an existing application.
package sfgo

import (
	"flag"
	"fmt"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"

	"golang.org/x/mod/module"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Run consumes one CodeGeneratorRequest and writes only its response to stdout.
func Run() error {
	var opts codegen.Options
	var flags flag.FlagSet
	flags.StringVar(&opts.GoModule, "go_module", "", "application Go module")
	flags.StringVar(&opts.TemplateDir, "dir", "", "template override directory")
	flags.StringVar(&opts.DB, "db", "", "none, sqlite, postgres or mysql")
	flags.BoolVar(&opts.Connect, "connect", false, "serve browser RPCs through Kratos")
	return plugin.RunPortable(protogen.Options{ParamFunc: flags.Set}, func(gen *protogen.Plugin) error {
		plan, err := prepare(gen, opts)
		if err != nil {
			return err
		}
		return plan.Emit(func(name string, body []byte) error {
			_, err := gen.NewGeneratedFile(name, "").Write(body)
			return err
		})
	})
}

// Plan lets the application check storage and choose the frontend from the
// same projection before writing any bindings. Render uses that exact model.
type Plan struct {
	plugin.Application
	model *codegen.ProjectModel
	opts  codegen.Options
}

func Prepare(opts codegen.Options, fds *descriptorpb.FileDescriptorSet) (*Plan, error) {
	opts.GoOnly = true
	gen, err := opts.NewPlugin(fds)
	if err != nil {
		return nil, err
	}
	return prepare(gen, opts)
}

// InferStorage inspects application inputs before a database is selected.
// A descriptor set containing only imports cannot opt a project into SQL.
func InferStorage(opts codegen.Options, fds *descriptorpb.FileDescriptorSet) ([]*codegen.ResourceSpec, error) {
	if roots, _ := opts.DescriptorInputs(fds); len(roots) == 0 {
		return nil, nil
	}
	opts.DB = ""
	plan, err := Prepare(opts, fds)
	if err != nil {
		return nil, err
	}
	return plan.Storage, nil
}

// Database is the dialect resolved from the plugin options and CRUD contracts.
func (p *Plan) Database() string { return p.model.DB }

// Emit renders a fresh application without incremental ownership metadata.
func (p *Plan) Emit(emit func(string, []byte) error) error {
	return p.EmitWithStubs(nil, emit)
}

// EmitWithStubs emits each ordinary RPC in its own editable file when the
// caller also requests the original inline service for ownership checks.
func (p *Plan) EmitWithStubs(inline func(string, []byte), emit func(string, []byte) error) error {
	return p.model.RenderGo(p.opts, codegen.GoOutput{Emit: emit, InlineRPC: inline})
}

// Render retains the ownership and incremental method rules of the destination.
func (p *Plan) Render(root string) error {
	opts := p.opts
	opts.Custom = nil
	for _, ct := range p.opts.Custom {
		if !ct.SQLC {
			opts.Custom = append(opts.Custom, ct)
		}
	}
	return p.model.RenderGo(opts, codegen.GoOutput{Root: root})
}

// RenderSQLC runs only after sqlc and before module resolution and Wire.
func (p *Plan) RenderSQLC(root string, generated bool) error {
	var late []codegen.CustomTemplate
	for _, ct := range p.opts.Custom {
		if ct.SQLC {
			if !generated {
				return fmt.Errorf("custom template %q requires bindings.sqlc and fresh sqlc output", ct.Name)
			}
			late = append(late, ct)
		}
	}
	if len(late) == 0 {
		return nil
	}
	model := *p.model
	queries, err := codegen.ReadSQLCQueries(root)
	if err != nil {
		return err
	}
	model.Queries = queries
	return model.RenderCustom(root, late)
}

func prepare(gen *protogen.Plugin, opts codegen.Options) (*Plan, error) {
	if opts.GoModule == "" {
		return nil, fmt.Errorf("sf _plugin go requires opt: go_module=<module>")
	}
	if err := module.CheckImportPath(opts.GoModule); err != nil {
		return nil, fmt.Errorf("invalid go_module: %w", err)
	}
	switch opts.DB {
	case "", "none", "sqlite", "postgres", "mysql":
	default:
		return nil, fmt.Errorf("unknown database dialect %q", opts.DB)
	}
	opts.GoOnly = true
	opts.DefaultLanguage = v2.TargetLanguage_TARGET_LANGUAGE_GO
	model, err := codegen.ParsePlugin(opts, gen)
	if err != nil {
		return nil, err
	}
	if err = plugin.ValidateProjection(gen, model.Arch, opts.DefaultLanguage); err != nil {
		return nil, err
	}
	if model.DB == "" {
		model.DB = "none"
		starters, err := codegen.SelectStarters(model.Arch, opts.DefaultLanguage)
		if err != nil {
			return nil, err
		}
		if len(starters) > 0 {
			model.DB = "sqlite"
		}
	}
	storage, err := model.StarterStorage()
	if err != nil {
		return nil, err
	}
	return &Plan{model: model, opts: opts, Application: plugin.Application{Arch: model.Arch, Resources: storage, Storage: storage}}, nil
}

// ValidateGeneration checks output constraints that do not apply to descriptor
// inspection, e.g. a file defining only application options is valid for lint.
func (p *Plan) ValidateGeneration() error {
	return p.model.ValidateGo()
}

func (p *Plan) CheckBindings(root string) error {
	if p.model.DB == "none" || len(p.model.Operations) > 0 {
		return p.model.LoadBindings(root)
	}
	return nil
}
