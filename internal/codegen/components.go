package codegen

import (
	"fmt"
	"go/token"
	"os"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// Package is shared by the architecture templates and the two single-feature presets.
func (p *ProjectModel) Package() string {
	if p.components {
		return "components"
	}
	return "biz"
}

// EmitComponents uses an already validated Go projection. There are no service
// files, SDK views, storage providers or application bindings to resolve here.
func (p ProjectModel) EmitComponents(dir string, emit func(string, []byte) error) error {
	if emit == nil || !p.GoOnly || p.Bindings != nil {
		return fmt.Errorf("components require an unbound Go projection and a plugin output")
	}
	for _, s := range p.Services {
		if !token.IsIdentifier(s.Resource + "Component") {
			return fmt.Errorf("%s has invalid Go resource %q", s.FullName, s.Resource)
		}
	}
	for _, warning := range p.PipelineWarnings {
		fmt.Fprintln(os.Stderr, "[codegen]", warning)
	}
	p.components = true
	return p.generateArchitecture(GoOutput{Emit: emit}, dir)
}

// The template plugin also sees non-Go cells. A component projection must
// select the same Go inputs as the application, without pulling in a server,
// SQL, unrelated worker runtimes or changes to a host's module.
func goComponents(model *ProjectModel) *ProjectModel {
	p := *model
	p.components = true
	p.Services = nil
	for _, s := range model.Services {
		if s.Cell != nil && s.Cell.IsInput() && s.Cell.Deployment.Language == v2.TargetLanguage_TARGET_LANGUAGE_GO {
			p.Services = append(p.Services, s)
		}
	}
	return &p
}

type behaviorView struct {
	*ProjectModel
	GoBehaviors []GoBehavior
}

func standaloneBehavior(_ CustomTemplate, model *ProjectModel) (any, error) {
	p := goComponents(model)
	behaviors, err := p.GoBehaviors()
	if err != nil {
		return nil, err
	}
	if len(behaviors) == 0 {
		return nil, fmt.Errorf("go-fsm requires a Go cell with a generated behavior")
	}
	for _, b := range behaviors {
		if !token.IsIdentifier(b.Resource + "Step") {
			return nil, fmt.Errorf("invalid Go behavior resource %q", b.Resource)
		}
	}
	return behaviorView{p, behaviors}, nil
}

func standaloneEffects(_ CustomTemplate, model *ProjectModel) (any, error) {
	p := goComponents(model)
	if err := p.bindFieldBehavior(); err != nil {
		return nil, err
	}
	plan, err := p.goEffects()
	if err != nil {
		return nil, err
	}
	if !plan.HasRequests || plan.Embeddings {
		return nil, fmt.Errorf("go-effects requires unary Go effects without embedding or writer runtimes")
	}
	for _, consumer := range plan.Consumers {
		for _, call := range consumer.Calls {
			if call.Writer {
				return nil, fmt.Errorf("go-effects: %s needs the application writer runtime", call.FullName)
			}
		}
	}
	for _, dep := range plan.Imports {
		if strings.HasPrefix(dep.PkgImportPath, "generated.local/") && p.GoModule == "" {
			return nil, fmt.Errorf("go-effects requires go_package, an M mapping or go_module for %s", dep.PkgImportPath)
		}
	}
	return plan, nil
}
