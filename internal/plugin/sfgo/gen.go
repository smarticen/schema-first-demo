// Package sfgo emits the Go application layers of a Kratos project.
// In buf.gen.yaml use strategy: all, local: [sf, _plugin, go] and
// opt: go_module=example.com/app. Direct output is a fresh set of files.
// Use sf generate for incremental updates to an existing application.
package sfgo

import (
	"flag"
	"fmt"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"

	"golang.org/x/mod/module"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Run consumes one CodeGeneratorRequest and writes only its response to stdout.
func Run() error {
	var opts codegen.Options
	var components bool
	var flags flag.FlagSet
	flags.StringVar(&opts.GoModule, "go_module", "", "application Go module")
	flags.StringVar(&opts.TemplateDir, "dir", "", "template override directory")
	flags.StringVar(&opts.DB, "db", "", "none, sqlite, postgres or mysql")
	flags.BoolVar(&opts.Connect, "connect", false, "serve browser RPCs through Kratos")
	flags.BoolVar(&components, "components", false, "emit only a standalone Go architecture package")
	return plugin.RunPortable(protogen.Options{ParamFunc: flags.Set}, func(gen *protogen.Plugin) error {
		if components {
			if opts.Connect || (opts.DB != "" && opts.DB != "none") {
				return fmt.Errorf("components=true cannot generate a database or Connect server, omit db and connect")
			}
			opts.DB = "none" // Skip application storage inference.
		}
		plan, err := prepare(gen, opts)
		if err != nil {
			return err
		}
		emit := func(name string, body []byte) error {
			_, err := gen.NewGeneratedFile(name, "").Write(body)
			return err
		}
		if components {
			return plan.model.EmitComponents(opts.TemplateDir, emit)
		}
		return plan.Emit(false, emit)
	})
}

// Plan lets the application check storage and choose the frontend from the
// same projection before writing any bindings. Render uses that exact model.
type Plan struct {
	plugin.Application
	ApplicationName string
	SQLC            bool
	TransactionRPCs map[string]bool // Populated by CheckBindings for documentation.
	model           *codegen.ProjectModel
	opts            codegen.Options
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

// Emit renders a fresh application, optionally with one editable file per ordinary RPC.
func (p *Plan) Emit(splitRPCs bool, emit func(string, []byte) error) error {
	return p.model.RenderGo(p.opts, codegen.GoOutput{Emit: emit, SplitRPCs: splitRPCs})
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
	return model.RenderCustom(root, p.opts.TemplateDir, late)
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

// CheckBindings also validates transaction-only projects. LoadBindings changes
// the transaction dependencies of the service constructors. Keep the unbound
// model intact for a later standalone emission or a different project root.
func (p *Plan) CheckBindings(root string) error {
	p.TransactionRPCs = nil
	p.ApplicationName, p.SQLC = "", false
	model := *p.model
	model.Services = make([]*codegen.ServiceModel, len(p.model.Services))
	for i, svc := range p.model.Services {
		copyService := *svc
		model.Services[i] = &copyService
	}
	if err := model.LoadBindings(root); err != nil {
		return err
	}
	p.TransactionRPCs = model.Bindings.TransactionRPCs()
	if b := model.Bindings; b != nil {
		p.ApplicationName, p.SQLC = b.Application, b.SQLC
	}
	return nil
}

// PublicRPCs describes the selected Go methods after CheckBindings. Additional
// RPCs on a CRUD service are still owned by the application.
func (p *Plan) PublicRPCs() []codegen.RPCPlan {
	starters := make(map[string]bool)
	for _, r := range p.Resources {
		starters[r.FullName] = true
	}
	out := []codegen.RPCPlan{}
	for _, s := range p.model.PublicServices() {
		methods := s.Cell.Descriptor().Methods()
		for _, m := range s.Methods {
			md := methods.ByName(protoreflect.Name(m.ProtoName))
			rpc := codegen.PlanRPC(md)
			rpc.TransactionWrapped = p.TransactionRPCs[string(md.FullName())]
			switch {
			case m.Composition != nil:
				rpc.Handler = "query-" + m.Composition.Shape
			case s.IsCRUD && m.CRUDRole != "":
				rpc.Handler = "crud"
				if starters[s.FullName] {
					rpc.Handler = "starter"
				}
			}
			out = append(out, rpc)
		}
	}
	return out
}

// PipelineAdapters lists the extra generic constructors emitted by the Go
// runtime template, independently of any typed pipeline or stage bindings.
func (p *Plan) PipelineAdapters() []backend.Capability {
	var rows []backend.Capability
	for _, s := range p.model.UnboundPipelineCells() {
		rows = append(rows, backend.Capability{
			Subject: s.FullName, Feature: "pipeline-adapter", Support: backend.Generated,
			Detail: fmt.Sprintf("generic go-streams constructor New%sPipeline only, parallelism %d, application owns routing and kernel", s.Resource, s.CellParallelism()),
		})
	}
	return rows
}
