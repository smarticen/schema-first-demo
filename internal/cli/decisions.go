package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"schema-first-demo/internal/conformance/gosource"
	"schema-first-demo/internal/modelproof"
)

func (o proveOptions) validateDecisions() error {
	if o.decisions != "" && (o.refinement == "" || o.input != "" || o.peer != "") {
		return fmt.Errorf("--decisions requires --refinement and a single project with business source")
	}
	return nil
}

type decisionInputs struct {
	code             modelproof.DecisionInput
	rules, agreement []byte
}

func (o proveOptions) attachDecisions(ctx context.Context, p *modelproof.Proof) (*modelproof.Proof, error) {
	in, err := o.extractDecisions(ctx)
	if err != nil {
		return nil, err
	}
	if o.before != nil && !reflect.DeepEqual(o.before, in) {
		return nil, fmt.Errorf("business source, bindings or proofs changed during verification")
	}
	return p.WithDecisions(in.code, in.rules, in.agreement)
}

// Use the same workspace replacement as the application tests and binary.
// A standalone prove can also use the project's own materialized go.mod.
func (o proveOptions) extractDecisions(ctx context.Context) (*decisionInputs, error) {
	source, err := filepath.Abs(o.dir)
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfigForTarget(source, o.target)
	if err != nil {
		return nil, err
	}
	if !cfg.plan().GoModule() {
		return nil, fmt.Errorf("no decision source adapter for %s", cfg.Target)
	}
	var in decisionInputs
	for _, file := range []struct {
		name string
		dst  *[]byte
	}{
		{"decisions.json", &in.code.Manifest}, {"Rules.lean", &in.rules}, {"Decisions.lean", &in.agreement},
	} {
		*file.dst, err = os.ReadFile(filepath.Join(o.decisions, file.name))
		if err != nil {
			return nil, err
		}
	}
	var m modelproof.DecisionManifest
	if err := json.Unmarshal(in.code.Manifest, &m); err != nil {
		return nil, fmt.Errorf("decisions.json: %w", err)
	}
	app, env := filepath.Join(source, cfg.Codegen.BusinessDir), buildToolEnv()
	if o.generated != "" {
		tmp, err := os.MkdirTemp("", "sf-decision-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		generated, err := filepath.Abs(o.generated)
		if err != nil {
			return nil, err
		}
		app, env, err = applicationBuild(source, generated, tmp, cfg, env)
		if err != nil {
			return nil, err
		}
	}
	var bindings []gosource.Binding
	for _, b := range m.Bindings {
		bindings = append(bindings, gosource.Binding{Function: b.Function, Caller: b.Caller, Use: b.Use})
	}
	fns, err := gosource.Extract(ctx, app, env, m.Package, bindings)
	if err != nil {
		return nil, err
	}
	in.code.Adapter = "go"
	in.code.Sources = make(map[string][]byte)
	for i, f := range fns {
		in.code.Sources[f.File] = f.Source
		in.code.Sources[f.CallerFile] = f.CallerSource
		in.code.Functions = append(in.code.Functions, modelproof.Decision{
			Service: m.Bindings[i].Service, Function: f.Name, Body: f.Body, Params: f.Params, Result: f.Result,
		})
	}
	return &in, nil
}
