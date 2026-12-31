package cli_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"
)

type inspectedPlan struct {
	Version                                int
	Name, Target, Runtime, DB, Application string
	GoModule                               string `json:"go_module"`
	RPCs                                   []codegen.RPCPlan
	Capabilities                           []backend.Capability
	Presets                                []struct{ Name, Preset, Out string }
}

func planTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			files[path+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(filepath.Join(root, path))
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Test the CLI boundary, including tool diagnostics and failure paths.
func runPlan(t *testing.T, root, failure string, args ...string) []byte {
	t.Helper()
	before := planTree(t, root)
	cmd := exec.CommandContext(t.Context(), buildTestSF(t), append([]string{"plan", "--dir", root}, args...)...)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if !maps.Equal(before, planTree(t, root)) {
		t.Fatal("sf plan changed the project")
	}
	if failure != "" {
		if err == nil || len(out) != 0 || !strings.Contains(diagnostics.String(), failure) {
			t.Fatalf("wanted %q on stderr only, got %v, stdout=%s stderr=%s", failure, err, out, &diagnostics)
		}
	} else if err != nil {
		t.Fatalf("sf plan %v: %v\n%s", args, err, &diagnostics)
	}
	return out
}

func inspectPlan(t *testing.T, root string, args ...string) inspectedPlan {
	t.Helper()
	raw := runPlan(t, root, "", append(args, "--format=json")...)
	var p inspectedPlan
	if err := json.Unmarshal(raw, &p); err != nil || p.Version != 1 || p.RPCs == nil || p.Presets == nil || p.Capabilities == nil {
		t.Fatalf("invalid plan: %v\n%s", err, raw)
	}
	return p
}

func TestPlanCompositionAndEffects(t *testing.T) {
	root := t.TempDir()
	const relative = "fulfillment/v1/fulfillment.proto"
	raw, err := os.ReadFile("../../proto/testdata/" + relative)
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, root, relative, string(raw))
	runPlan(t, root, "compose requires bindings.application", "--format=json")
	writeEchoFile(t, root, "schema/bindings/app.yaml", "application: App\n")
	writeEchoFile(t, root, "buf.gen.custom.yaml", "invalid plugin plan, must not run")
	p := inspectPlan(t, root)
	if p.GoModule != "example.org/shipping" || p.Application != "App" || p.Target != "go" || p.DB != "none" || len(p.RPCs) != 2 {
		t.Fatalf("wrong source inference or RPCs: %+v", p)
	}
	const service = "/fulfillment.v1.ShippingService/"
	if p.RPCs[0].RPC != service+"Delivery" || p.RPCs[0].Handler != "query-chain" ||
		p.RPCs[1].RPC != service+"Overview" || p.RPCs[1].Handler != "query-join" ||
		p.RPCs[1].Input != "fulfillment.v1.Request" || p.RPCs[1].Output != "fulfillment.v1.Summary" {
		t.Fatal(p.RPCs)
	}
	features := map[string]backend.Support{}
	for _, c := range p.Capabilities {
		features[c.Feature] = c.Support
	}
	for _, name := range []string{"behavior", "query-chain", "query-join", "effect-direct"} {
		if features[name] != backend.Generated || features["effect-binding"] != backend.ApplicationRequired {
			t.Fatalf("missing %s or its application obligations: %+v", name, features)
		}
	}
	runPlan(t, root, "requires a Go consumer", "--target=typescript", "--format=json")
}

func TestPlanTransactionsAndViews(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, "sf.yaml", echoConfig+`target: fullstack
db: postgres
codegen:
  custom:
    - name: tools
      preset: mcp
      out: tools
`)
	writeEchoFile(t, root, "proto/api/ledger/v1/ledger.proto", `syntax = "proto3";
package ledger.v1;
import "sf/arch/v2/arch.proto";
message Record { string name = 1; }
service LedgerService {
  rpc Apply(Record) returns (Record) {
    option (sf.arch.v2.port) = {
      policy: {transaction: "atomic"}
      operation: {kind: KIND_COMMAND invalidates: ["balance"]}
    };
  }
  rpc Check(Record) returns (Record) {
    option (sf.arch.v2.port) = {
      policy: {transaction: "read"}
      operation: {kind: KIND_QUERY view: "balance" projection: ["name"]}
    };
  }
  rpc Watch(Record) returns (stream Record);
}
`)
	const binding = "schema/bindings/app.yaml"
	writeEchoFile(t, root, binding, "application: App\ntransaction_effect: wrong\n")
	runPlan(t, root, "matches no RPC", "--format=json")
	writeEchoFile(t, root, binding, "application: App\ntransaction_effect: atomic\n")
	p := inspectPlan(t, root)
	if p.Runtime != "kratos" || p.DB != "postgres" || len(p.Presets) != 1 || p.Presets[0].Preset != "mcp" ||
		len(p.RPCs) != 3 || !p.RPCs[0].TransactionWrapped || p.RPCs[0].Handler != "application" ||
		p.RPCs[1].Transaction != "read" || p.RPCs[1].TransactionWrapped || !p.RPCs[2].ServerStream {
		t.Fatalf("wrong transaction projection: %+v", p)
	}
	txt := string(runPlan(t, root, ""))
	for _, want := range []string{"[generated] /ledger.v1.LedgerService/Check view", "command-form", "invalidates", "transaction=atomic transaction_wrapped=true", "transaction=read transaction_wrapped=false", "preset=mcp"} {
		if !strings.Contains(txt, want) {
			t.Errorf("missing %q in %s", want, txt)
		}
	}
	runPlan(t, root, "requires the fullstack", "--target=go", "--format=json")
}

func TestPlanModelsAndExistingApplications(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, modelFile, compactModel)
	writeEchoFile(t, root, "proto/api/echo/v1/echo.proto", echoProto)
	for _, target := range []string{"go", "typescript", "fullstack"} {
		p := inspectPlan(t, root, "--target", target)
		if p.Target != target || p.DB != "sqlite" || (p.Runtime == "node") != (target == "typescript") || len(p.RPCs) != 11 {
			t.Fatalf("%s: %+v", target, p)
		}
		for _, r := range p.RPCs {
			want := "starter"
			if r.RPC == "/echo.v1.EchoService/Echo" {
				want = "application"
			}
			if r.Handler != want {
				t.Fatalf("%s: %+v", target, r)
			}
		}
	}
	existing := t.TempDir()
	writeEchoFile(t, existing, "go.mod", "module example.com/echo\n")
	writeEchoFile(t, existing, "proto/api/echo/v1/echo.proto", echoProto)
	writeEchoFile(t, existing, "proto/third_party/sf/arch/v2/arch.proto", "old copy")
	writeEchoFile(t, existing, ".sf/api.binpb", "unrelated")
	if p := inspectPlan(t, existing); p.GoModule != "example.com/echo" || len(p.RPCs) != 1 {
		t.Fatal(p)
	}
	runPlan(t, existing, "--target requires", "--target=go", "--format=json")
}

func TestPlanPresetsAndInvalidConfig(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, "sf.yaml", echoConfig+"codegen:\n  custom: [{name: invalid, preset: unknown, out: docs}]\n")
	runPlan(t, root, "unknown template preset", "--format=json")
	runPlan(t, root, "unsupported format", "--format=xml")
	runPlan(t, root, "unsupported target", "--target=invalid")
	var catalog struct {
		Version int
		Presets []codegen.PresetInfo
	}
	raw := runPlan(t, root, "", "--presets", "--format=json")
	if err := json.Unmarshal(raw, &catalog); err != nil || catalog.Version != 1 || !reflect.DeepEqual(catalog.Presets, codegen.Presets()) {
		t.Fatalf("bad catalog: %v %s", err, raw)
	}
}

func TestPlanWorkers(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, "sf.yaml", echoConfig)
	mustRunSF(t, root, buildTestSF(t), "add", "pipeline", "scan", "--coordinator")
	a := runPlan(t, root, "", "--format=json")
	b := runPlan(t, root, "", "--format=json")
	if !bytes.Equal(a, b) || !json.Valid(a) {
		t.Fatal("unstable JSON")
	}
	for _, key := range []string{`"rpcs": []`, `"feature": "pipeline"`, `"feature": "worker-binding"`, `"feature": "pipeline-dispatch"`} {
		if !bytes.Contains(a, []byte(key)) {
			t.Fatalf("missing %s in %s", key, a)
		}
	}
}

func TestPlanPipelineAdapters(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, "sf.yaml", echoConfig)
	sf := buildTestSF(t)
	for _, name := range []string{"routed", "standalone"} {
		mustRunSF(t, root, sf, "add", "cell", name, "--paradigm=pipeline", "--workers=3")
	}
	file := "proto/api/routed/v1/routed.proto"
	contract, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, root, file, string(contract)+`
option (sf.arch.v2.file_arch) = {
  manifest: { topology: { channels: [{
    id: "input"
    src: { cell: "external" port: "source" }
    dst: { cell: "routed.v1.RoutedService" port: "inbox" }
    message_type: "routed.v1.RoutedCommand"
    interaction: INTERACTION_KIND_ASYNC_MESSAGE
    transport: WIRE_TRANSPORT_KAFKA_NATS
    backpressure: { kind: BACKPRESSURE_KIND_DROP_NEWEST capacity: 256 }
  }] } }
};
`)
	features := map[string]string{}
	for _, c := range inspectPlan(t, root).Capabilities {
		switch c.Feature {
		case "pipeline-stage", "pipeline-adapter", "pipeline":
			if c.Support != backend.Generated || features[c.Subject] != "" {
				t.Fatalf("ambiguous stage binding: %+v", c)
			}
			features[c.Subject] = c.Feature
			if c.Feature == "pipeline-adapter" && (!strings.Contains(c.Detail, "NewRoutedPipeline") || !strings.Contains(c.Detail, "parallelism 3")) {
				t.Fatal(c)
			}
		}
	}
	if !maps.Equal(features, map[string]string{"routed.v1.RoutedService": "pipeline-adapter", "standalone.v1.StandaloneService": "pipeline-stage"}) {
		t.Fatal(features)
	}
}

func TestPlanCRUDWithCustomMethod(t *testing.T) {
	root := t.TempDir()
	writeEchoFile(t, root, "sf.yaml", echoConfig)
	mustRunSF(t, root, buildTestSF(t), "add", "resource", "entry", "--fields=title:string")
	file := "proto/api/entry/v1/entry.proto"
	contract, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	writeEchoFile(t, root, file, strings.Replace(string(contract), "service EntryService {", "service EntryService {\n  rpc Copy(Entry) returns (Entry);", 1))
	for _, target := range []string{"go", "typescript"} {
		p := inspectPlan(t, root, "--target", target, "--db=mysql")
		if p.DB != "mysql" || len(p.RPCs) != 6 {
			t.Fatal(p)
		}
		for _, r := range p.RPCs {
			want := "application"
			if target == "go" && r.RPC != "/entry.v1.EntryService/Copy" {
				want = "crud"
			}
			if r.Handler != want {
				t.Fatalf("%s: %+v", target, r)
			}
		}
	}
}
