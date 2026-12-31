package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"schema-first-demo/internal/plugin/sftopology"
)

// The lexicographic order of "step10" and "step2" differs from their
// execution order. Check that the topology plugin preserves the full route.
func TestLongPipelineCertificate(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf")
	}
	for _, tool := range []string{"buf"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires " + tool)
		}
	}
	const count, capacity = 128, 256
	sf, root := buildTestSF(t), t.TempDir()
	dir := filepath.Join(root, "compute")
	// The direct Buf invocation below needs a workspace with the framework
	// options installed. A blank model only contains application inputs.
	layout := filepath.Join(root, "layout")
	mustRunSF(t, root, sf, "template", "export", "--layout", "--target", "typescript", layout)
	mustRunSF(t, root, sf, "new", dir, "-r", layout)
	stages := make([]string, count)
	for i := range stages {
		stages[i] = fmt.Sprintf("step%d:%d", i, 1+i%4)
	}
	mustRunSF(t, dir, sf, "add", "pipeline", "frames", "--stages", strings.Join(stages, ","), "--capacity", fmt.Sprint(capacity))
	plan := fmt.Sprintf(`{"version":"v2","plugins":[{"local":[%q,"_plugin","topology"],"opt":"default_language=typescript","out":".","strategy":"all"}]}`, sf)
	mustRunSF(t, dir, "buf", "generate", "proto/api", "--template", plan)
	raw, err := os.ReadFile(filepath.Join(dir, "topology.json"))
	if err != nil {
		t.Fatal(err)
	}
	var graph sftopology.Graph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.PipelineWarnings) != 0 || len(graph.Pipelines) != 1 || len(graph.Pipelines[0].Stages) != count {
		t.Fatal("topology plugin omitted part of the pipeline")
	}
	var budget uint64
	for i, s := range graph.Pipelines[0].Stages {
		if s.Service != fmt.Sprintf("frames.v1.FramesStep%dService", i) || int(s.Parallelism) != 1+i%4 || s.Capacity != capacity {
			t.Fatalf("stage %d differs from the declared route: %+v", i, s)
		}
		budget += uint64(s.Parallelism) + uint64(s.Capacity)
	}
	if budget == 0 {
		t.Fatal("expected positive pipeline budget")
	}
}

func TestOfflinePipelineDocs(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf and the OpenAPI plugin")
	}
	sf, root := buildTestSF(t), t.TempDir()
	mustRunSF(t, root, sf, "new", "compute", "--schema-only", "--target", "typescript")
	mustRunSF(t, root, sf, "add", "pipeline", "frames", "--dir", "compute")
	for _, public := range []bool{false, true} {
		flags := []string{"docs", "export", "--dir", "compute", "--out", "model.md"}
		if public {
			flags = append(flags, "--public")
		}
		mustRunSF(t, root, sf, flags...)
		raw, err := os.ReadFile(filepath.Join(root, "model.md"))
		if err != nil {
			t.Fatal(err)
		}
		document := string(raw)
		for _, term := range []string{"frames.v1.FramesBatchRef", "frames.v1.FramesInspectService", "`generation`", "`uint64`", "本地流水线"} {
			if strings.Contains(document, term) == public {
				t.Errorf("public=%t: unexpected visibility for %q", public, term)
			}
		}
		if !public && strings.Count(document, "## frames.v1.FramesBatchRef\n") != 1 {
			t.Error("all stages should share one message definition")
		}
		links := regexp.MustCompile(`\]\(#([^)]+)\)`).FindAllStringSubmatch(document, -1)
		if len(links) == 0 || strings.Contains(document, "../openapi.yaml") {
			t.Error("the offline index should link to existing sections in this file")
		}
		for _, link := range links {
			if strings.Count(document, `<a id="`+link[1]+`"></a>`) != 1 {
				t.Errorf("missing or ambiguous target %q", link[1])
			}
		}
	}
}

func TestPipelineCoordinatorFromSchema(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, Wire and Go tooling")
	}
	sf, root := buildTestSF(t), t.TempDir()
	mustRunSF(t, root, sf, "new", "compute", "--schema-only", "--target", "go")
	mustRunSF(t, root, sf, "add", "pipeline", "frames", "--dir", "compute", "--stages", "inspect:2,compute:1", "--capacity", "1", "--coordinator")
	model := filepath.Join(root, "compute")
	// An old library already exposes a typed operation. Keep one stage a
	// direct transform and supply the other through a capability.
	source := filepath.Join(model, "proto/api/frames/v1/frames.proto")
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	const provider = `
service ArchiveService {
  option (sf.arch.v2.cell) = { internal: true };
  rpc Inspect (FramesBatchRef) returns (FramesBatchRef) {
    option (sf.arch.v2.port) = { policy: { timeout_ms: 5000 } };
  }
}

// The caller may record the chosen result after checking its revision.
service RecorderService {
  option (sf.arch.v2.cell) = { internal: true needs: { rpc: "frames.v1.JournalService.Append" } };
}
service JournalService {
  option (sf.arch.v2.cell) = {
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_APPEND_ONLY_LOG }
    concurrency: { model: CONCURRENCY_MODEL_SINGLE_WRITER }
  };
  rpc Append (FramesBatchRef) returns (FramesBatchRef) {
    option (sf.arch.v2.port) = {
      interaction: INTERACTION_KIND_ASYNC_MESSAGE
      backpressure: { kind: BACKPRESSURE_KIND_BOUNDED_BLOCK capacity: 8 }
      policy: { timeout_ms: 100 }
    };
  }
}

// The same application also collects expired inputs on a timer.
service ExpiryService {
  option (sf.arch.v2.cell) = {
    internal: true
    state: { access_mode: STATE_ACCESS_MODE_STATELESS }
    concurrency: { model: CONCURRENCY_MODEL_DATAFLOW_PIPELINE parallelism: 2 }
    ports: [{
      port_name: "sweep" direction: PORT_DIRECTION_IN message_type: "frames.v1.Tick"
      interaction: INTERACTION_KIND_TIMER_TICK timer_interval_ms: 1000
    }]
  };
}
message Tick {}
`
	const binding = `needs: { rpc: "frames.v1.ArchiveService.Inspect" }
    state: { access_mode: STATE_ACCESS_MODE_SHARED_READ_VIEW }`
	combined := strings.Replace(string(raw), "state: { access_mode: STATE_ACCESS_MODE_SHARED_READ_VIEW }", binding, 1) + provider
	if err := os.WriteFile(source, []byte(combined), 0644); err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(root, "generated")
	mustRunSF(t, model, sf, "generate", "--out", generated)
	for _, name := range []string{"coordinator_test.go", "dispatch_effects_test.go"} {
		probe, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(generated, "internal/biz", name), probe, 0644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runBin(generated, "go", "test", "-race", "-timeout", "1m", "-v", "./internal/biz")
	if err != nil {
		t.Fatalf("generated coordinator: %v\n%s", err, out)
	}
	for _, test := range []string{"TestCoordinator", "TestBoundEffectStage", "TestWriterEffectReplacement", "TestFramesCoordinatorBehavior", "TestArchPollerBoundAndDrain", "TestArchPipelineInterruptedDrain", "TestNativeStopBudget/cleanup"} {
		if !strings.Contains(out, "PASS: "+test+" ") {
			t.Errorf("missing passing generated test %s\n%s", test, out)
		}
	}
	for _, public := range []bool{false, true} {
		flags := []string{"docs", "export", "--dir", "compute", "--out", "coordinator.md"}
		if public {
			flags = append(flags, "--public")
		}
		mustRunSF(t, root, sf, flags...)
		doc, err := os.ReadFile(filepath.Join(root, "coordinator.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, term := range []string{"FramesCoordinatorService", "ReenterAfter", "FramesInspectService", "30000", "frames.v1.ArchiveService.Inspect"} {
			if strings.Contains(string(doc), term) == public {
				t.Errorf("public=%t: unexpected visibility for %q", public, term)
			}
		}
	}
	mustRunSF(t, root, sf, "add", "pipeline", "tiles", "--dir", "compute", "--coordinator")
	tiles, err := os.ReadFile(filepath.Join(model, "proto/api/tiles/v1/tiles.proto"))
	if err != nil || !strings.Contains(string(tiles), "TilesComputeService") || strings.Contains(string(tiles), "TilesPublishService") {
		t.Fatalf("default coordinator must not queue a publication: %v\n%s", err, tiles)
	}
}
