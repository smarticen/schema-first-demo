package modelproof

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"schema-first-demo/internal/conformance/gosource"
)

const jobManifest = `{"package":"worker","bindings":[{"service":"behavior.v1.JobService","function":"start","caller":"dispatch","use":"start(cancel)"}]}`

const jobRules = `import Implementation
open SfCore Job

def Rules.start : Decision.Model Refinements.«behavior.v1.JobService» Bool Bool where
  expected cancel := !cancel
  Context := Nat × Bool
  input := Prod.snd
  effect c go := if go then some (State.queued c.1, Action.start, State.running c.1)
    else some (State.queued c.1, Action.cancel, State.cancelled)
  step := by
    rintro ⟨n,b⟩ s a t h
    cases b <;> cases h
    · exact Move.start _
    · exact Move.cancel _
  nonempty := ⟨(0,false),_,_,_,rfl⟩
`

const jobDecisions = `import Rules
import Code

theorem Agreement.start : ∀ x, BusinessCode.start x = Rules.start.expected x := by
  intro cancel
  rfl
`

func jobInput(t *testing.T, ret string) DecisionInput {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "worker"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"go.mod":        "module example.org/app\n\ngo 1.26\n",
		"worker/run.go": "package worker\nfunc dispatch(cancel bool) int { if start(cancel) {return 1}; return 0 }\nfunc start(cancel bool) bool { return " + ret + " }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var m DecisionManifest
	if err := json.Unmarshal([]byte(jobManifest), &m); err != nil {
		t.Fatal(err)
	}
	b := m.Bindings[0]
	fs, err := gosource.Extract(t.Context(), dir, append(os.Environ(), "GOWORK=off"), m.Package,
		[]gosource.Binding{{Function: b.Function, Caller: b.Caller, Use: b.Use}})
	if err != nil {
		t.Fatal(err)
	}
	f := fs[0]
	return DecisionInput{Adapter: "go", Manifest: []byte(jobManifest), Sources: map[string][]byte{f.File: f.Source},
		Functions: []Decision{{Service: b.Service, Function: f.Name, Params: f.Params, Result: f.Result, Body: f.Body}}}
}

func TestDecisionScope(t *testing.T) {
	for _, invalid := range []string{
		strings.Replace(jobManifest, "caller", "Caller", 1), strings.Replace(jobManifest, "caller", "unexpected", 1),
		strings.Replace(jobManifest, `"bindings"`, `"bindings":[], "bindings"`, 1),
		strings.Replace(jobManifest, `,"use":"start(cancel)"`, "", 1),
	} {
		var m DecisionManifest
		if err := json.Unmarshal([]byte(invalid), &m); err == nil {
			t.Errorf("accepted ambiguous manifest %q", invalid)
		}
	}
	model := sample(t, "behavior")
	p, err := model.WithRefinement(jobModule(t))
	if err != nil {
		t.Fatal(err)
	}
	code := jobInput(t, "!cancel")
	bind := func(p *Proof, in DecisionInput) (*Proof, error) {
		return p.WithDecisions(in, []byte(jobRules), []byte(jobDecisions))
	}
	verified, err := bind(p, code)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := verified.auditFiles()
	if err != nil {
		t.Fatal(err)
	}
	if verified.DecisionCount() != 1 || p.DecisionCount() != 0 || bytes.Equal(p.Source, verified.Source) ||
		!bytes.Contains(files["Code.lean"], []byte("(!x0)")) ||
		!bytes.Contains(files["DecisionCheck.lean"], []byte("rule0.Consistent")) {
		t.Fatal("missing binding or independent obligations")
	}
	for _, invalid := range []*Proof{model, verified} {
		if _, err := bind(invalid, code); err == nil {
			t.Fatal("invalid proof order")
		}
	}
	for _, functions := range [][]Decision{nil, {code.Functions[0], code.Functions[0]}, {{Service: "other.Service", Function: "start"}}} {
		bad := code
		bad.Functions = functions
		if _, err := bind(p, bad); err == nil {
			t.Errorf("accepted %v", functions)
		}
	}
	code.Sources["worker/run.go"][0] = 'X'
	changed, err := bind(p, code)
	if err != nil || bytes.Equal(changed.Source, verified.Source) {
		t.Fatalf("source drift not bound: %v", err)
	}
}

// Use the real checked Job definition and change *only* production Go,
// with no new trajectories and no change to the specification.
func testDecisionModule(t *testing.T, model *Proof, dir string, run func(...string) (string, error)) {
	t.Helper()
	base, err := model.WithRefinement(jobModule(t))
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	compile := func(name, rejection string) {
		t.Helper()
		out, err := run("env", "lean", "-o", ".lake/build/lib/lean/"+name+".olean", name+".lean")
		if (rejection == "") != (err == nil) || !strings.Contains(out, rejection) {
			t.Fatalf("%s, expected %q: %v\n%s", name, rejection, err, out)
		}
	}
	build := func(expression string) {
		t.Helper()
		p, err := base.WithDecisions(jobInput(t, expression), []byte(jobRules), []byte(jobDecisions))
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range p.decisions.files {
			write(name, data)
		}
	}
	check := func(rejection string) {
		t.Helper()
		out, err := run("env", "lean", "--run", "DecisionCheck.lean")
		if (rejection == "") != (err == nil) || !strings.Contains(out, rejection) {
			t.Fatalf("expected %q: %v\n%s", rejection, err, out)
		}
	}
	write("Implementation.lean", base.refinement.module)
	build("!cancel")
	for _, name := range []string{"Implementation", "Rules", "RuleCheck", "Code", "Decisions"} {
		compile(name, "")
	}
	check("")
	write("business-source.json", []byte("{}"))
	check("business source snapshot differs")
	write("Decisions.lean", []byte(jobDecisions+"\nprivate axiom unused : False\n"))
	compile("Decisions", "")
	check("unexpected axiom dependencies")
	write("Decisions.lean", []byte("import Rules\nimport Code\ntheorem Agreement.start : True := trivial\n"))
	compile("Decisions", "")
	check("Type mismatch")
	build("cancel")
	compile("Code", "")
	compile("Decisions", "rfl")
}
