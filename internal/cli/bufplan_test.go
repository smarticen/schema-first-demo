package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/codegen"

	"go.yaml.in/yaml/v3"
)

func TestGoMappingsFromApplicationBufPlan(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	root := t.TempDir()
	putFixture(t, root, "sf.yaml", "name: demo\ngo_module: example.org/demo\ndb: none\n")
	putFixture(t, root, "proto/third_party/common/v1/row.proto", `syntax = "proto3";
package common.v1;
message Row { string id = 1; }
`)
	putFixture(t, root, "proto/api/store/v1/store.proto", `syntax = "proto3";
package store.v1;
import "common/v1/row.proto";
option go_package = "example.org/old;old";
service StoreService { rpc Get(common.v1.Row) returns (common.v1.Row); }
`)
	const config = `version: v2
plugins:
  - local: [/bin/protoc-gen-go-grpc]
    out: api
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative,Mcommon/v1/row.proto=example.org/first,Mcommon/v1/row.proto=example.org/shared;rowpb,Mstore/v1/store.proto=example.org/demo/api/store/v1;storepb
  - local: [sf, _plugin, policy]
    out: api
  - local: custom
    out: docs
    opt: Mcommon/v1/row.proto=example.org/private
`
	path := putFixture(t, root, "buf.gen.yaml", config)
	if err := prepareAPIWorkspace(root, "example.org/demo"); err != nil {
		t.Fatal(err)
	}
	if err := Lint(root, false); err != nil {
		t.Fatal(err)
	}
	fds, err := buildAPIDescriptors(root, buildToolEnv())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := readGoBufPlan(root, targetGo)
	if err != nil {
		t.Fatal(err)
	}
	opts := codegen.Options{GoOnly: true, GoMappings: plan.mappings, IncludeFile: apiInputs(root)}
	model, err := codegen.ParseDescriptors(opts, fds)
	if err != nil {
		t.Fatal(err)
	}
	service := model.Services[0]
	if service.PkgImportPath != "example.org/demo/api/store/v1" || service.Methods[0].InputImport != "example.org/shared" {
		t.Fatal("model did not use the last protoc-gen-go mapping")
	}
	raw, err := plan.render(root, "/bin/sf", "example.org/demo", "", fds)
	if err != nil {
		t.Fatal(err)
	}
	var output struct{ Plugins []struct{ Opt any } }
	if err := yaml.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 2} {
		opts := pluginOptions(output.Plugins[i].Opt)
		if len(opts) != 3 || opts[1] != "Mcommon/v1/row.proto=example.org/shared;rowpb" ||
			opts[2] != "Mstore/v1/store.proto=example.org/demo/api/store/v1;storepb" {
			t.Fatalf("inconsistent options for plugin %d: %v", i, opts)
		}
	}
	if output.Plugins[3].Opt != "Mcommon/v1/row.proto=example.org/private" || fixtureContent(t, path) != config {
		t.Fatal("overwrote custom plugin mappings or the source plan")
	}
	putFixture(t, root, "buf.gen.yaml", strings.Replace(config, "local: protoc-gen-go", "local: another-plugin", 1))
	if err := Lint(root, false); err == nil || !strings.Contains(err.Error(), "common/v1/row.proto") {
		t.Fatalf("expected a missing mapping when only custom plugins declare one, got %v", err)
	}
}

// A local plugin should see only the API roots as FileToGenerate, with
// imports available for resolving types. An app can also supply its own inputs.
func TestApplicationPluginInputs(t *testing.T) {
	for _, tool := range []string{"buf", "protoc-gen-go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("requires %s", tool)
		}
	}
	source, output := t.TempDir(), t.TempDir()
	putFixture(t, output, "proto/third_party/shared/v1/ref.proto", `syntax = "proto3";
package shared.v1;
option go_package = "example.org/shared/v1";
message Ref {}
`)
	putFixture(t, output, "proto/api/store/v1/store.proto", `syntax = "proto3";
package store.v1;
import "shared/v1/ref.proto";
option go_package = "example.org/store/v1";
message Record {shared.v1.Ref ref=1;}
`)
	if err := prepareAPIWorkspace(output, "example.org/demo"); err != nil {
		t.Fatal(err)
	}
	env := buildToolEnv()
	fds, err := buildAPIDescriptors(output, env)
	if err != nil {
		t.Fatal(err)
	}
	const plan = `version: v2
plugins:
  - local: protoc-gen-go
    out: gen/custom
    opt: paths=source_relative
`
	run := func(body string) error {
		putFixture(t, source, "buf.gen.custom.yaml", body)
		return generateAppPlugins(source, output, env, fds)
	}
	if err := run(plan); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(output, "gen/custom/store/v1/store.pb.go")) || fileExists(filepath.Join(output, "gen/custom/shared/v1/ref.pb.go")) || dirExists(filepath.Join(source, "gen")) {
		t.Fatal("wrong input selection or output root")
	}
	putFixture(t, source, "proto/events/log/v1/log.proto", `syntax = "proto3";
package log.v1;
option go_package = "example.org/log/v1";
message Entry {}
`)
	if err := run(plan + "inputs:\n  - directory: proto/events\n"); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(output, "gen/custom/log/v1/log.pb.go")) {
		t.Fatal("ignored application inputs")
	}
	if err := run(plan + "clean: true\n"); err == nil {
		t.Fatal("permitted destructive cleanup in a shared workspace")
	}
}
