package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sfproto "schema-first-demo/proto"
)

// The model producer alone uses sf.yaml. The existing host only runs Buf and Go.
func TestBufGoComponents(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, protoc-gen-go and the Go race detector")
	}
	sf, model, host := buildTestSF(t), t.TempDir(), t.TempDir()
	t.Setenv("GOWORK", "off")
	writeEchoFile(t, model, "sf.yaml", echoConfig)
	mustRunSF(t, model, sf, "add", "pipeline", "scan", "--coordinator")
	pipeline, err := os.ReadFile(filepath.Join(model, "proto/api/scan/v1/scan.proto"))
	if err != nil {
		t.Fatal(err)
	}
	arch, err := sfproto.FS.ReadFile("sf/arch/v2/arch.proto")
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, host, "proto/sf/arch/v2/arch.proto", string(arch))
	writeEchoFile(t, host, "proto/scan/v1/scan.proto", string(pipeline))
	const catalog = `syntax = "proto3";
package catalog.v1;
import "sf/arch/v2/arch.proto";
import "scan/v1/scan.proto";
option go_package = "example.org/host/contracts";
message Receipt { uint32 size = 1; }
service ReaderService {
  option (sf.arch.v2.cell) = { internal: true };
  rpc Read(scan.v1.ScanBatchRef) returns (Receipt) { option idempotency_level = NO_SIDE_EFFECTS; }
}
service CatalogService {
  rpc Inspect(scan.v1.ScanBatchRef) returns (Receipt) {
    option (sf.arch.v2.port) = {
      operation: { kind: KIND_QUERY view: "catalog" compose: { chain: "catalog.v1.ReaderService.Read" } }
    };
  }
}
`
	writeEchoFile(t, host, "proto/catalog/v1/catalog.proto", catalog)
	writeEchoFile(t, host, "buf.yaml", "version: v2\nmodules:\n  - path: proto\n")
	writeEchoFile(t, host, "buf.gen.yaml", fmt.Sprintf(`version: v2
plugins:
  - local: protoc-gen-go
    out: .
    opt: [module=example.org/host, Mscan/v1/scan.proto=example.org/host/batch, Msf/arch/v2/arch.proto=example.org/host/arch]
  - local: [%q, _plugin, go]
    strategy: all
    out: workers
    opt: [components=true, go_module=example.org/host, Mscan/v1/scan.proto=example.org/host/batch]
`, sf))
	const module = `module example.org/host

go 1.26.0

require (
	buf.build/go/protovalidate v1.4.1
	github.com/asynkron/protoactor-go v0.0.0-20261230144113-1abe3223ebd3
	github.com/qmuntal/stateless v1.8.0
	github.com/reugn/go-streams v0.13.0
	golang.org/x/sync v0.25.0
	google.golang.org/protobuf v1.36.12
)
`
	writeEchoFile(t, host, "go.mod", module)
	probe, err := os.ReadFile("testdata/components_test.go")
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, host, "host_test.go", string(probe))
	if out, err := runBin(host, "buf", "generate"); err != nil {
		t.Fatalf("buf generate: %v\n%s", err, out)
	}
	if raw, err := os.ReadFile(filepath.Join(host, "go.mod")); err != nil || string(raw) != module {
		t.Fatal("plugin changed the host module")
	}
	files, err := os.ReadDir(filepath.Join(host, "workers"))
	if err != nil || len(files) != 8 {
		t.Fatalf("unexpected component outputs %v: %v", files, err)
	}
	for _, file := range files {
		if file.IsDir() || !strings.HasPrefix(file.Name(), "arch_") {
			t.Errorf("unexpected output %s", file.Name())
		}
	}
	if out, err := runBin(host, "go", "mod", "tidy"); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, out)
	}
	deps, err := runBin(host, "go", "list", "-deps", "-test", "./...")
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, deps)
	}
	for _, forbidden := range []string{"schema-first-demo", "go-kratos", "google/wire", "database/sql\n"} {
		if strings.Contains(deps, forbidden) {
			t.Errorf("component pulled in %s", forbidden)
		}
	}
	out, err := runBin(host, "go", "test", "-race", "-count=1", "-v", "./...")
	if err != nil {
		t.Fatalf("go test: %v\n%s", err, out)
	}
	for _, test := range []string{"TestHost", "TestArchLifecycle", "TestArchPipelineFlow", "TestScanCoordinatorBehavior", "TestCatalogEffectsRequireHandlers"} {
		if !strings.Contains(out, "PASS: "+test+" ") {
			t.Errorf("missing %s\n%s", test, out)
		}
	}

	// Both projections must reject a conflicting execution boundary.
	const custom = `service CatalogService {
  option (sf.arch.v2.cell) = { codegen_boundary: { boundary: CODEGEN_BOUNDARY_FULL_CUSTOM } };`
	writeEchoFile(t, host, "proto/catalog/v1/catalog.proto", strings.Replace(catalog, "service CatalogService {", custom, 1))
	for plugin, option := range map[string]string{"go": "components=true", "template": "preset=go-effects"} {
		config := fmt.Sprintf("version: v2\nplugins:\n  - local: [%q, _plugin, %s]\n    strategy: all\n    out: invalid\n    opt: [%s, go_module=example.org/host]\n", sf, plugin, option)
		if out, err := runBin(host, "buf", "generate", "--template", config); err == nil || !strings.Contains(out, "cannot compose a fully custom") {
			t.Errorf("%s: %v\n%s", option, err, out)
		}
	}
}
