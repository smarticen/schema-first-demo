package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	putFixture(t, root, runtimeFile, "package biz\nimport _ \"github.com/reugn/go-streams/flow\"\n")
	if got := apply(); !strings.Contains(got, "github.com/reugn/go-streams v0.13.0") ||
		strings.Contains(got, "go-disruptor") || strings.Contains(got, "thejerf") || got != apply() {
		t.Fatalf("pipeline only: %s", got)
	}
	putFixture(t, root, runtimeFile, `package biz
import (
	_ "github.com/reugn/go-streams/flow"
	_ "github.com/reugn/go-streams/extension"
	_ "github.com/smarty/go-disruptor"
	_ "github.com/thejerf/suture/v4"
)`)
	if got := apply(); !strings.Contains(got, "github.com/smarty/go-disruptor v0.5.0") ||
		!strings.Contains(got, "github.com/thejerf/suture/v4 v4.0.6") || strings.Count(got, "go-streams") != 1 {
		t.Fatalf("added more cells: %s", got)
	}
	custom := mod + `
require github.com/reugn/go-streams v0.12.0
replace github.com/smarty/go-disruptor => ../fork
exclude github.com/thejerf/suture/v4 v4.0.6
`
	putFixture(t, root, "go.mod", custom)
	if got := apply(); got != custom {
		t.Fatalf("user directives have priority: %s", got)
	}
}
