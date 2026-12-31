package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintReportsRuntimeCapabilities(t *testing.T) {
	if _, err := exec.LookPath("buf"); err != nil {
		t.Skip("requires buf")
	}
	// Use exactly the same declarations on both backends. Omitted language
	// selects the target runtime without editing the input file.
	const schema = `syntax = "proto3";
package job.v1;
import "sf/arch/v2/arch.proto";
service JobService {
  option (sf.arch.v2.cell) = {
    internal: true
    concurrency: {model: CONCURRENCY_MODEL_SINGLE_WRITER}
    state: {access_mode: STATE_ACCESS_MODE_OWNED_EXCLUSIVE}
    supervision: {strategy: SUPERVISION_STRATEGY_ONE_FOR_ONE max_restarts: 3}
    codegen_boundary: {boundary: CODEGEN_BOUNDARY_PURE_KERNEL_HOOK kernel_contract: "JobKernel"}
    behavior: {states: ["ready", "done"] initial: "ready" terminal: ["done"]
      transitions: [{source: "ready" event: "run" target: "done"}]}
  };
}
`
	root := t.TempDir()
	file := filepath.Join(root, "job", "v1", "job.proto")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(schema), 0644); err != nil {
		t.Fatal(err)
	}
	sf := buildTestSF(t)
	for _, tc := range []struct{ target, supervision, behavior string }{{"go", "generated", "generated"}, {"typescript", "model-only", "model-only"}} {
		log := mustRunSF(t, root, sf, "lint", "--target", tc.target)
		for feature, support := range map[string]string{"supervision": tc.supervision, "kernel-hook": "application-required", "behavior": tc.behavior} {
			line := "[" + support + "] " + tc.target + " job.v1.JobService " + feature
			if !strings.Contains(log, line) {
				t.Errorf("missing %s in %s", line, log)
			}
		}
	}
}
