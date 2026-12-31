package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecutionOutputDrift(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s %v", out, err)
	}
	putFixture(t, root, "internal/biz/arch_custom.go", "package biz")
	if err := checkGenerated(root, "web"); err != nil {
		t.Fatalf("handwritten code flagged as generated: %v", err)
	}
	names := []string{"arch_effects_gen.go", "arch_effects_gen_test.go", "transaction_effects_gen.go",
		"embedding_effect_gen.go", "arch_dispatch_gen.go", "arch_behavior_gen.go", "arch_behavior_gen_test.go"}
	for _, name := range names {
		putFixture(t, root, "internal/biz/"+name, "package biz")
	}
	err := checkGenerated(root, "web")
	for _, name := range names {
		if err == nil || !strings.Contains(err.Error(), "internal/biz/"+name) {
			t.Errorf("missing generated file %s in drift report: %v", name, err)
		}
	}
}

func TestRuntimeModuleDefaults(t *testing.T) {
	const mod = "module example.org/app\n\ngo 1.26\n"
	const runtimeFile = "internal/biz/arch_runtime_gen.go"
	root := t.TempDir()
	putFixture(t, root, "go.mod", mod)
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	apply := func() string {
		t.Helper()
		if err := seedRuntimeModules(root, os.Environ()); err != nil {
			t.Fatal(err)
		}
		return fixtureContent(t, filepath.Join(root, "go.mod"))
	}
	if got := apply(); got != mod {
		t.Fatalf("no generated runtime: %s", got)
	}
	putFixture(t, root, "internal/biz/arch_behavior_gen.go", "package biz\nimport _ \"github.com/qmuntal/stateless\"\n")
	if got := apply(); !strings.Contains(got, "github.com/qmuntal/stateless v1.8.0") || strings.Contains(got, "protoactor-go") {
		t.Fatalf("behavior only: %s", got)
	}
	putFixture(t, root, runtimeFile, "package biz\nimport _ \"github.com/reugn/go-streams/flow\"\n")
	if got := apply(); !strings.Contains(got, "github.com/reugn/go-streams v0.13.0") ||
		strings.Contains(got, "go-disruptor") || strings.Contains(got, "protoactor-go") || strings.Contains(got, "golang.org/x/sync") || got != apply() {
		t.Fatalf("pipeline only: %s", got)
	}
	putFixture(t, root, runtimeFile, `package biz
import (
	_ "github.com/reugn/go-streams/flow"
	_ "github.com/reugn/go-streams/extension"
	_ "github.com/smarty/go-disruptor"
	_ "golang.org/x/sync/errgroup"
	_ "github.com/asynkron/protoactor-go/actor"
)`)
	if got := apply(); !strings.Contains(got, "github.com/smarty/go-disruptor v0.5.0") ||
		!strings.Contains(got, "github.com/asynkron/protoactor-go v0.0.0-20261230144113-1abe3223ebd3") ||
		!strings.Contains(got, "golang.org/x/sync v0.25.0") || strings.Count(got, "go-streams") != 1 {
		t.Fatalf("added more cells: %s", got)
	}
	custom := mod + `
require github.com/reugn/go-streams v0.12.0
require github.com/qmuntal/stateless v1.7.0
replace github.com/smarty/go-disruptor => ../fork
replace github.com/asynkron/protoactor-go => ../actor-fork
exclude golang.org/x/sync v0.25.0
`
	putFixture(t, root, "go.mod", custom)
	if got := apply(); got != custom {
		t.Fatalf("user directives have priority: %s", got)
	}
}
