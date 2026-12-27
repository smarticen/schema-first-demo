package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/conformance"
	"schema-first-demo/internal/conformance/goprobe"
	"schema-first-demo/internal/conformance/tsprobe"
	"schema-first-demo/internal/modelproof"

	"google.golang.org/protobuf/types/descriptorpb"
)

// observe binds both targets to one source snapshot. The peer supplies
// compiled observations and a target language, never a replacement model.
func (o proveOptions) observe(ctx context.Context, p *modelproof.Proof) (*modelproof.Proof, string, error) {
	target := o.target
	if o.input == "" && target == "" {
		src, err := LoadConfig(o.dir)
		if err != nil {
			return nil, "", err
		}
		target = src.Target
	}
	if target == "" {
		target = targetGo
	}
	var peer *modelproof.Proof
	var peerTarget string
	if o.peer != "" {
		cfg, err := LoadConfig(o.peer)
		if err != nil {
			return nil, "", fmt.Errorf("--peer: %w", err)
		}
		if cfg.language() == p.Contract.Target {
			return nil, "", fmt.Errorf("--peer requires a different backend language, got %s and %s", target, cfg.Target)
		}
		peerTarget = cfg.Target
		peer, err = p.Retarget(cfg.language())
		if err != nil {
			return nil, "", fmt.Errorf("--peer projection: %w", err)
		}
		if err = o.checkBindings(peer, "--peer"); err != nil {
			return nil, "", err
		}
		if o.requirePipeline && (len(peer.Pipelines) == 0 || len(peer.Warnings) != 0) {
			return nil, "", fmt.Errorf("expected a complete local pipeline for --peer %s", cfg.Target)
		}
	}
	report, err := bindGenerated(ctx, o.generated, target, p)
	if err != nil || peer == nil {
		return p, report, err
	}
	other, err := bindGenerated(ctx, o.peer, peerTarget, peer)
	if err != nil {
		return nil, "", fmt.Errorf("--peer: %w", err)
	}
	pair, err := modelproof.Pair(p, peer)
	if err != nil {
		return nil, "", err
	}
	return pair, report + "\n" + other + "\nLean verified agreement of the Go and TypeScript application contracts.", nil
}

// Source, materialized API and observed modules are three different inputs.
// Never use the workspace's cached .sf/api.binpb or rerun a generator here.
func bindGenerated(ctx context.Context, dir, target string, p *modelproof.Proof) (string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return "", err
	}
	if isSchemaOnlyDir(root) {
		return "", fmt.Errorf("--generated needs a built application, got a schema-only directory %s", root)
	}
	if cfg.language() != p.Contract.Target {
		return "", fmt.Errorf("generated target %q uses a different language from the source projection", cfg.Target)
	}
	if cfg.Target != target {
		return "", fmt.Errorf("generated target %q does not match model target %q", cfg.Target, target)
	}
	fds, _, err := proofDescriptors(root, "", "")
	if err != nil {
		return "", err
	}
	if err = checkMaterialized(p, fds, root); err != nil {
		return "", fmt.Errorf("materialized model: %w", err)
	}
	if err = conformance.Topology(root, p.Contract); err != nil {
		return "", err
	}
	e := modelproof.Evidence{Web: cfg.hasTypeScript()}
	if cfg.Target != targetTypeScript {
		plan, err := readGoBufPlan(root, cfg.Target)
		if err != nil {
			return "", err
		}
		opts := codegen.Options{GoOnly: true, GoModule: cfg.GoModule, GoMappings: plan.mappings, DB: cfg.DB, Connect: e.Web,
			IncludeFile: func(name string) bool { return p.Contract.Files[name] }}
		if e.Routes, err = conformance.GoRoutes(root, opts, fds, p.Contract); err != nil {
			return "", err
		}
		if e.Workers, err = conformance.GoWorkers(root, opts, fds, p.Contract); err != nil {
			return "", err
		}
		observed, err := goprobe.Check(ctx, root, cfg.GoModule, fds, p.Contract, e.Web)
		if err != nil {
			return "", err
		}
		if err = goprobe.CheckOfficial(ctx, root, fds, opts); err != nil {
			return "", err
		}
		e.GoRaw, e.GoRuntime = observed.Raw, observed.Runtime
		e.Server, e.Backend, e.BackendFaults = observed.Registered, observed.Descriptors, observed.Faults
		e.BackendResponses, e.Access = observed.Responses, observed.Access
	}
	if e.Web {
		web := filepath.Join(root, cfg.Web.Dir)
		node := cfg.Target == targetTypeScript
		observed, err := tsprobe.Check(ctx, web, fds, p.Contract, node)
		if err != nil {
			return "", err
		}
		e.TSRaw, e.WireRaw = observed.Raw, observed.WireRaw
		e.SDK, e.Browser = observed.SDK, observed.Browser
		if p.Contract.HasBrowserRoute() {
			if node {
				e.BackendResponses = observed.Responses
			} else {
				e.ClientResponses = observed.Responses
			}
		}
		if node {
			if err = conformance.NodeRuntime(web, p.Contract, len(observed.Workers) != 0); err != nil {
				return "", err
			}
			e.Access = observed.Access
			e.Routes, e.Server, e.Workers = observed.Routes, observed.Registered, observed.Workers
			e.Backend, e.BackendFaults = observed.Descriptors, observed.Faults
		} else {
			e.Client, e.ClientFaults = observed.Descriptors, observed.Faults
		}
	}
	if err = p.Bind(e); err != nil {
		return "", err
	}
	clients := ""
	if e.Web {
		clients = fmt.Sprintf(", SDK=%d, browser=%d", len(e.SDK), len(e.Browser))
	}
	return fmt.Sprintf("Checked generated %s contracts (Protobuf inputs=%d, registered RPCs=%d%s, wired pipelines=%d, typed mailboxes=%d, standalone stages=%d, error contracts=%d, access challenges=%d).",
		cfg.Target, len(p.Contract.Files), len(e.Server), clients, len(e.Routes), len(p.Actors), len(p.Operators), len(e.BackendFaults), len(e.Access)), nil
}

func checkMaterialized(p *modelproof.Proof, app *descriptorpb.FileDescriptorSet, dir string) error {
	// Reconcile the application's physical files and direct Buf inputs
	// with the original FileToGenerate. An excluded file can be absent
	// from the descriptor set or replaced by a same-named dependency.
	pending, err := (proveOptions{dir: dir}).proofInputs(app)
	if err != nil {
		return err
	}
	if err = p.SetInputs(pending); err != nil {
		return err
	}
	src := p.Contract
	want, got := map[string]*descriptorpb.FileDescriptorProto{}, map[string]*descriptorpb.FileDescriptorProto{}
	for _, f := range src.Descriptors.File {
		want[f.GetName()] = f
	}
	for _, f := range app.File {
		got[f.GetName()] = f
	}
	seen := map[string]bool{}
	for i := 0; i < len(pending); i++ {
		name := pending[i]
		if seen[name] {
			continue
		}
		seen[name] = true
		if err := src.CompareFile(want[name], got[name]); err != nil {
			return err
		}
		pending = append(pending, want[name].Dependency...)
		pending = append(pending, want[name].OptionDependency...)
	}
	return nil
}
