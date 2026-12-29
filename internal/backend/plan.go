// Package backend selects the application projections for both the CLI and
// protoc-gen-sf-app. Targets name bundles of artifacts, not source languages.
package backend

import (
	"fmt"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

const (
	Go         = "go"
	FullStack  = "fullstack"
	TypeScript = "typescript"
)

type Runtime string

const (
	Kratos Runtime = "kratos"
	Node   Runtime = "node"
)

// Artifact identifies a unit generated and inspected by one adapter.
// TypeScriptPackage includes the matching server when the runtime is Node.
type Artifact string

const (
	GoModule          Artifact = "go-module"
	TypeScriptPackage Artifact = "typescript-package"
	customPlugins     Artifact = "custom-plugins" // Optional CLI Buf plan.
)

// Language resolves omitted deployment languages only. Web selects the
// TypeScript SDK independently of the server runtime and of any UI pages.
type Plan struct {
	Language v2.TargetLanguage
	Runtime  Runtime
	Web      bool
	generate []Artifact
	observe  []Artifact
}

var targets = map[string]Plan{
	Go: {
		Language: v2.TargetLanguage_TARGET_LANGUAGE_GO, Runtime: Kratos,
		generate: []Artifact{customPlugins, GoModule},
		observe:  []Artifact{GoModule},
	},
	FullStack: {
		Language: v2.TargetLanguage_TARGET_LANGUAGE_GO, Runtime: Kratos, Web: true,
		generate: []Artifact{TypeScriptPackage, customPlugins, GoModule},
		observe:  []Artifact{GoModule, TypeScriptPackage},
	},
	TypeScript: {
		Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, Runtime: Node, Web: true,
		generate: []Artifact{TypeScriptPackage, customPlugins},
		observe:  []Artifact{TypeScriptPackage},
	},
}

// Lookup returns the zero plan for an unknown target. Use Resolve when
// accepting unvalidated flags, project settings or saved generation state.
func Lookup(target string) Plan {
	if target == "" {
		target = Go
	}
	return targets[target]
}

func Resolve(target string) (Plan, error) {
	p := Lookup(target)
	if p.Runtime == "" {
		return Plan{}, fmt.Errorf("unsupported target %q (choose go, fullstack or typescript)", target)
	}
	return p, nil
}

func (p Plan) GoModule() bool   { return slices.Contains(p.generate, GoModule) }
func (p Plan) NodeServer() bool { return p.Runtime == Node }
func (p Plan) ConnectGo() bool  { return p.GoModule() && p.Web }
func (p Plan) TypeScript() bool { return slices.Contains(p.generate, TypeScriptPackage) }

// UsesTool is shared by doctor and installation. Node's embedded SQLite
// worker needs no migration toolchain. Server databases use Atlas for both
// runtimes, while only the Go module generates type-safe queries with sqlc.
func (p Plan) UsesTool(name, db string) bool {
	switch name {
	case "git", "buf":
		return true
	case "node", "npm":
		return p.TypeScript()
	case "sqlc":
		return p.GoModule() && db != "none"
	case "atlas":
		return db == "postgres" || db == "mysql" || (p.GoModule() && db != "none")
	default:
		return p.GoModule()
	}
}

// Adapters register implementations for a single operation. The plan owns
// selection and order. Extra registrations are never invoked.
type Adapters map[Artifact]func() error

func (p Plan) Generate(a Adapters, custom func() error) error {
	return p.run(p.generate, a, custom)
}

func (p Plan) Observe(a Adapters) error {
	return p.run(p.observe, a, nil)
}

// Resolve every required adapter before running the first one. The optional
// CLI slot follows SDK generation and precedes Go generation when present.
func (p Plan) run(order []Artifact, a Adapters, custom func() error) error {
	if p.Runtime == "" || len(order) == 0 {
		return fmt.Errorf("missing artifact plan for runtime %q", p.Runtime)
	}
	steps := make([]func() error, 0, len(order))
	for _, artifact := range order {
		fn := a[artifact]
		if artifact == customPlugins {
			fn = custom
			if fn == nil {
				continue
			}
		}
		if fn == nil {
			return fmt.Errorf("missing %s adapter for %s", artifact, p.Runtime)
		}
		steps = append(steps, fn)
	}
	for _, run := range steps {
		if err := run(); err != nil {
			return err
		}
	}
	return nil
}
