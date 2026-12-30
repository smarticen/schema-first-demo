package sftypescript

import (
	"fmt"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/plugin"

	"google.golang.org/protobuf/compiler/protogen"
)

// Plan is shared by standalone generation and the workspace preflight.
type Plan struct {
	plugin.Application
	Services ServicePlan
	pages    []Page
	views    viewPlan
	gen      *protogen.Plugin
	node     bool
	db       string
}

func Prepare(gen *protogen.Plugin, lang v2.TargetLanguage, db string) (*Plan, error) {
	switch db {
	case "none", "sqlite", "postgres", "mysql":
	default:
		return nil, fmt.Errorf("unsupported TypeScript CRUD database %q (expected none, sqlite, postgres or mysql)", db)
	}
	arch, err := plugin.Architecture(gen, lang)
	if err != nil {
		return nil, err
	}
	target := backend.FullStack
	if lang == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT {
		target = backend.TypeScript
	}
	if err := backend.Lookup(target).ValidateOperations(arch); err != nil {
		return nil, err
	}
	resources, err := codegen.StarterResources(arch, lang)
	if err != nil {
		return nil, err
	}
	if db == "none" && lang == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT && len(resources) != 0 {
		return nil, fmt.Errorf("db: none cannot provide storage for Node CRUD resources")
	}
	app := plugin.Application{Arch: arch, Resources: resources}
	// Embedded Node SQLite stores are initialized in the generated worker.
	if db == "postgres" || db == "mysql" {
		app.Storage = resources
	}
	plan := &Plan{
		Application: app, Services: PlanServices(gen.Request.GetProtoFile(), arch, lang),
		gen: gen, node: lang == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, db: db,
	}
	plan.views, err = plan.bindViews()
	if err != nil {
		return nil, err
	}
	plan.pages, err = plan.Pages()
	if err != nil {
		return nil, err
	}
	return plan, nil
}
