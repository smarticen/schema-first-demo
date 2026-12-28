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
// execution order. Compare the real topology plugin to sf prove on the
// same inputs at a size beyond the elaborator's default recursion depth.
func TestLongPipelineCertificate(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Lean and Buf")
	}
	for _, tool := range []string{"buf", "lake"} {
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
	if len(graph.Pipelines) != 1 || len(graph.Pipelines[0].Stages) != count {
		t.Fatal("topology plugin omitted part of the pipeline")
	}
	var budget uint64
	for i, s := range graph.Pipelines[0].Stages {
		if s.Service != fmt.Sprintf("frames.v1.FramesStep%dService", i) || int(s.Parallelism) != 1+i%4 || s.Capacity != capacity {
			t.Fatalf("stage %d differs from the declared route: %+v", i, s)
		}
		budget += uint64(s.Parallelism) + uint64(s.Capacity)
	}
	report := mustRunSF(t, dir, sf, "prove", "--require-pipeline")
	if !strings.Contains(report, fmt.Sprintf("%s (%d stages, queued + running slots <= %d)", graph.Pipelines[0].Entry, count, budget)) {
		t.Fatalf("Lean and topology disagree: %s", report)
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
