package cli

import (
	"path/filepath"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"
	"schema-first-demo/internal/plugin/sfgo"
	"schema-first-demo/internal/plugin/sftypescript"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Generation, lint and Atlas inspect exactly the same plugin-selected inputs.
type applicationPlan struct {
	plugin.Application
	target   backend.Plan
	opts     codegen.Options
	goBuf    goBufPlan
	goApp    *sfgo.Plan
	services sftypescript.ServicePlan
}

func prepareApplication(root string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet) (*applicationPlan, error) {
	target, err := backend.Resolve(cfg.Target)
	if err != nil {
		return nil, err
	}
	include := apiInputs(root)
	goPlan, err := appGoBufPlan(root, cfg, fds)
	if err != nil {
		return nil, err
	}
	opts := codegen.Options{
		IncludeFile: include, GoMappings: goPlan.mappings,
		GoModule: cfg.GoModule, DefaultLanguage: target.Language, DB: cfg.DB,
		Connect: target.ConnectGo(), WebDir: cfg.Web.Dir,
		TemplateDir: filepath.Join(root, filepath.FromSlash(cfg.Codegen.TemplateDir)),
		Custom:      cfg.Codegen.Custom,
	}
	app := &applicationPlan{target: target, opts: opts, goBuf: goPlan}
	if target.NodeServer() {
		gen, err := opts.NewPlugin(fds)
		if err != nil {
			return nil, err
		}
		node, err := sftypescript.Prepare(gen, target.Language, cfg.DB)
		if err != nil {
			return nil, err
		}
		app.Application, app.services = node.Application, node.Services
	} else {
		app.goApp, err = sfgo.Prepare(opts, fds)
		if err != nil {
			return nil, err
		}
		if err := app.goApp.CheckBindings(root); err != nil {
			return nil, err
		}
		app.Application = app.goApp.Application
		if target.TypeScript() {
			app.services = sftypescript.PlanServices(fds.GetFile(), app.Arch, target.Language)
		}
	}
	return app, nil
}
