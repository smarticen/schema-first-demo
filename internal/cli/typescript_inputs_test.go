package cli

import (
	"slices"
	"testing"

	"schema-first-demo/internal/archir"

	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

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
	file := func(pkg string, names ...string) *descriptorpb.FileDescriptorProto {
		f := &descriptorpb.FileDescriptorProto{Package: proto.String(pkg)}
		for _, name := range names {
			f.Service = append(f.Service, &descriptorpb.ServiceDescriptorProto{Name: proto.String(name)})
		}
		return f
	}
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{
		file("common.v1", "Unused", "Remote"), file("app.v1", "Reader", "Worker"),
	}}
	arch := &archir.Architecture{CellByFullName: map[string]*archir.Cell{
		"app.v1.Reader": {}, "app.v1.Worker": {Internal: true}, "common.v1.Remote": {},
	}}
	plan, err := tsGenerationPlan(root, "", "sf", "", tsExcludedServices(fds, arch), true, "sqlite")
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
