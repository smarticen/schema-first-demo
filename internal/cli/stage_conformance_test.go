package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run the generated p-queue stage with a paused application kernel. A registry
// entry alone cannot show whether the declared limits reach the real worker.
func TestTypeScriptStandaloneStageConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Buf and Node")
	}
	sf, root := buildTestSF(t), t.TempDir()
	model, app := filepath.Join(root, "model"), filepath.Join(root, "app")
	mustRunSF(t, root, sf, "new", model, "--target", "typescript", "--schema-only")
	mustRunSF(t, model, sf, "add", "cell", "scoring", "--paradigm", "pipeline", "--workers", "4")
	mustRunSF(t, model, sf, "generate", "--out", app)
	web := filepath.Join(app, "web")
	const kernel = `export let entered = 0;
export let release: () => void;
const gate = new Promise<void>(resolve => { release = resolve; });
export async function handle() { entered++; await gate; }
`
	if err := os.WriteFile(filepath.Join(web, "server/cells/scoring.v1.ScoringService.ts"), []byte(kernel), 0600); err != nil {
		t.Fatal(err)
	}
	const probe = `import { Code } from "@connectrpc/connect";
import { openCells } from "./.build/server/gen/cells.js";
import { entered, release } from "./.build/server/cells/scoring.v1.ScoringService.js";
const stage = openCells()["scoring.v1.ScoringService"];
if (!stage) {
  console.log("removed");
} else {
  const denied = [];
  const jobs = Array.from({length: 4 + 256 + 1}, (_, i) => stage.send({}).catch(e => {
    if (e.code !== Code.ResourceExhausted) throw e;
    denied.push(i);
  }));
  await new Promise(resolve => setImmediate(resolve));
  const observation = entered !== 4 ? "parallelism" : denied.length === 0 ? "backpressure" :
    denied.length === 1 && denied[0] === 260 ? "declared" : "capacity";
  release();
  await Promise.all(jobs);
  await stage.close();
  if (entered + denied.length !== jobs.length) throw Error("lost a command");
  console.log(observation);
}`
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
		{"declared", original},
		{"capacity", strings.Replace(original, "capacity: 256", "capacity: 1", 1)},
		{"backpressure", strings.Replace(original, "block: false", "block: true", 1)},
		{"parallelism", strings.Replace(original, "parallelism: 4", "parallelism: 97", 1)},
		{"removed", prefix + "export function openCells(): Record<string, { close(): Promise<void> }> { return {}; }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "declared" && tc.source == original {
				t.Fatal("mutation did not apply")
			}
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			if log, err := runBin(web, "node", "node_modules/typescript/bin/tsc", "--project", "tsconfig.json"); err != nil {
				t.Fatalf("recompile: %v\n%s", err, log)
			}
			log, err := runBin(web, "node", "--input-type=module", "-e", probe)
			if err != nil || strings.TrimSpace(log) != tc.name {
				t.Fatalf("expected %s, got %v\n%s", tc.name, err, log)
			}
		})
	}
}
