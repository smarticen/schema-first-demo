package modelproof

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/formal"
)

func jobTraces(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../formal/lean/tests/job-traces.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTraceValidation(t *testing.T) {
	model := sample(t, "behavior")
	input := string(jobTraces(t))
	for _, tc := range []struct{ name, from, to, reason string }{
		{"unknown service", "behavior.v1.JobService", "unknown.Service", "no input behavior"},
		{"duplicate identity", "retry-success", "cancel", "unique"},
		{"whitespace", "retry-success", " retry-success", "nonblank"},
		{"empty ID", "retry-success", "", "nonblank"},
		{"wrong field case", `"event":`, `"Event":`, "unexpected"},
		{"duplicate key", `"id":`, `"id":"extra","id":`, "duplicate"},
		{"extra field", `"steps":`, `"guess":false,"steps":`, "unexpected"},
		{"missing field", `"source":"queued",`, "", "missing"},
		{"wrong initial", `"source":"queued"`, `"source":"running"`, "expected source"},
		{"broken join", `"source":"running"`, `"source":"queued"`, "expected source"},
		{"illegal transition", `"target":"running"`, `"target":"done"`, "undeclared edge"},
		{"unobserved cancellation", `"event":"cancel","target":"cancelled"`, `"event":"start","target":"running"`, "missing observed edge"},
		{"no execution", input, "[]", "missing observed edge"},
		{"trailing value", input, input + "[]", "JSON"},
		{"malformed encoding", input, "\xff", "UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(input, tc.from, tc.to, 1)
			if raw == input {
				t.Fatalf("missing mutation %s", tc.from)
			}
			if _, err := model.WithTraces([]byte(raw)); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("expected %s, got %v", tc.reason, err)
			}
		})
	}
	if _, err := sample(t, "pipeline").WithTraces([]byte(input)); err == nil {
		t.Fatal("traces without contracts were accepted")
	}
}

func TestTraceScope(t *testing.T) {
	p := sample(t, "behavior")
	raw := jobTraces(t)
	traced, err := p.WithTraces(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := traced.TraceSummary(); got != (TraceSummary{Executions: 2, Steps: 5, Edges: 4}) {
		t.Fatalf("wrong coverage: %+v", got)
	}
	raw[0] = 'X'
	if traced.traces.raw[0] != '[' || p.traces != nil {
		t.Fatal("trace attachment did not preserve the original snapshot")
	}
	if err := traced.Bind(Evidence{}); err == nil {
		t.Fatal("lost traces while rebinding")
	}
	if _, err := traced.Retarget(goLang); err == nil {
		t.Fatal("lost traces while retargeting")
	}
	if _, err := traced.WithTraces(jobTraces(t)); err == nil {
		t.Fatal("silently replaced a trace")
	}
	changed, err := p.WithTraces(append(jobTraces(t), '\n'))
	if err != nil || bytes.Equal(traced.Source, changed.Source) {
		t.Fatalf("certificate failed to pin exact raw bytes: %v", err)
	}
	// Even a syntactically suggestive ID remains a value in the proof.
	id := bytes.Replace(jobTraces(t), []byte("retry-success"), []byte(`雪\"\n#eval IO.println 1`), 1)
	if result, err := p.WithTraces(id); err != nil || bytes.Contains(result.Source, []byte("#eval")) {
		t.Fatalf("trace was not quoted as data: %v", err)
	}
}

func TestTraceEvidence(t *testing.T) {
	base := sample(t, "behavior")
	proof, err := base.WithTraces(jobTraces(t))
	if err != nil {
		t.Fatal(err)
	}
	files, marker, err := proof.auditFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["behavior-traces.json"], jobTraces(t)) ||
		!bytes.Contains(files["Obligations.lean"], []byte("BehaviorTrace.read?")) {
		t.Fatal("missing raw traces or independent reader")
	}
	project, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "evidence")
	if err := exportEvidence(dir, project, files, marker); err != nil {
		t.Fatal(err)
	}
	if err := proof.MatchEvidence(dir); err != nil {
		t.Fatal(err)
	}
	if err := base.MatchEvidence(dir); err == nil {
		t.Fatal("checked a narrower scope")
	}
	file := filepath.Join(dir, "behavior-traces.json")
	if err := os.WriteFile(file, bytes.ReplaceAll(jobTraces(t), []byte("retry-success"), []byte("other-success")), 0600); err != nil {
		t.Fatal(err)
	}
	if err := proof.MatchEvidence(dir); err == nil || !strings.Contains(err.Error(), "behavior-traces.json") {
		t.Fatalf("changed input: %v", err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("sh"); err == nil {
		out, err := exec.Command("sh", filepath.Join(dir, "replay.sh")).CombinedOutput()
		if err == nil || !bytes.Contains(out, []byte("behavior-traces.json")) {
			t.Fatalf("missing traces should fail before replay: %v\n%s", err, out)
		}
	}
}
