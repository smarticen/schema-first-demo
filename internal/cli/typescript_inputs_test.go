package cli

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestNodeCellDependencies(t *testing.T) {
	src, web := t.TempDir(), t.TempDir()
	putFixture(t, src, "gen/cell_runtime.ts", `import PQueue from "p-queue";`)
	putFixture(t, src, "gen/cells.ts", `import PQueue from 'p-queue';
import fnv1a from '@sindresorhus/fnv1a';`)
	err := checkNodeCellDeps(src, web)
	if err == nil || strings.Count(err.Error(), "p-queue@") != 1 ||
		!strings.Contains(err.Error(), "@sindresorhus/fnv1a@") || strings.Contains(err.Error(), "piscina@") {
		t.Fatalf("expected just the two imported server dependencies, got %v", err)
	}
	putFixture(t, web, "node_modules/p-queue/package.json", "{}")
	putFixture(t, web, "server/node_modules/@sindresorhus/fnv1a/package.json", "{}")
	if err := checkNodeCellDeps(src, web); err != nil {
		t.Fatal(err)
	}
}

func TestTSServiceFilterOnlyAppliesToSDKPlugins(t *testing.T) {
	root := t.TempDir()
	putFixture(t, root, tsPlan, `version: v2
plugins:
  - local: protoc-gen-es
    include_imports: true
    exclude_types: [app.v1.Hidden, common.v1.Unused]
  - remote: buf.build/connectrpc/query-es:v2.0.0
  - local: [sf, _plugin, typescript]
  - local: protoc-gen-doc
    out: docs
    exclude_types: [app.v1.Hidden]
`)
	excluded := []string{"app.v1.Worker", "common.v1.Unused"}
	plan, err := tsGenerationPlan(root, "", "sf", "", excluded, true, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	check := func(raw []byte, want ...[]string) {
		t.Helper()
		var config struct {
			Plugins []struct {
				Exclude []string `yaml:"exclude_types"`
			}
		}
		if err := yaml.Unmarshal(raw, &config); err != nil || len(config.Plugins) != len(want) {
			t.Fatalf("unexpected plugin plan: %v\n%s", err, raw)
		}
		for i, names := range want {
			if got := config.Plugins[i].Exclude; !slices.Equal(got, names) {
				t.Fatalf("plugin %d excludes %v, want %v\n%s", i, got, names, raw)
			}
		}
	}
	check(plan.sdk, []string{"app.v1.Hidden", "common.v1.Unused", "app.v1.Worker"}, []string{"app.v1.Worker", "common.v1.Unused"}, nil)
	check(plan.extra, []string{"app.v1.Hidden"})
}
