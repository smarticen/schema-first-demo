package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A standalone stage has neither an actor state nor a pipeline link.
// Rebuild each edit so stale JavaScript cannot cause the expected failure.
func TestTypeScriptStandaloneStageConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf, Node and Lean")
	}
	if _, err := exec.LookPath("lake"); err != nil {
		t.Skip("requires Lean")
	}
	sf, root := buildTestSF(t), t.TempDir()
	model, app := filepath.Join(root, "model"), filepath.Join(root, "app")
	cert := filepath.Join(root, "Application.lean")
	mustRunSF(t, root, sf, "new", model, "--target", "typescript", "--schema-only")
	mustRunSF(t, model, sf, "add", "cell", "scoring", "--paradigm", "pipeline", "--workers", "4")
	mustRunSF(t, model, sf, "generate", "--out", app)
	mustRunSF(t, model, sf, "prove", "--generated", app, "--out", cert)

	web := filepath.Join(app, "web")
	path := filepath.Join(web, "server/gen/cells.ts")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	original := string(src)
	// Keep a typed, empty registry so shutdown still compiles after removal.
	prefix, _, found := strings.Cut(original, "export function openCells()")
	if !found {
		t.Fatal("missing openCells")
	}
	for _, tc := range []struct{ name, source string }{
		{"capacity", strings.Replace(original, "capacity: 256", "capacity: 1", 1)},
		{"backpressure", strings.Replace(original, "block: false", "block: true", 1)},
		{"parallelism", strings.Replace(original, "parallelism: 4", "parallelism: 97", 1)},
		{"removed", prefix + "export function openCells(): Record<string, { close(): Promise<void> }> { return {}; }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.source == original {
				t.Fatal("mutation did not apply")
			}
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			if log, err := runBin(web, "node", "node_modules/typescript/bin/tsc", "--project", "tsconfig.json"); err != nil {
				t.Fatalf("recompile: %v\n%s", err, log)
			}
			log, err := runBin(model, sf, "prove", "--generated", app, "--check", cert)
			if err == nil || (!strings.Contains(log, "does not match the current application proof") &&
				!strings.Contains(log, "standalone") && !strings.Contains(log, "scoring.v1.ScoringService")) {
				t.Fatalf("expected standalone worker drift, got %v\n%s", err, log)
			}
		})
	}
}
