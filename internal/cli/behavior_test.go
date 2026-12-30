package cli

import (
	"strings"
	"testing"

	"schema-first-demo/internal/modelproof"
)

func TestRequireBehavior(t *testing.T) {
	opts := proveOptions{requireBehavior: true}
	if err := opts.checkBindings(&modelproof.Proof{}, "source"); err == nil {
		t.Fatal("empty projection passed strict behavior check")
	}
	p := &modelproof.Proof{BehaviorServices: []string{"app.Job"}, MissingBehaviors: []string{"app.Remote"}}
	if err := opts.checkBindings(p, "source"); err == nil || !strings.Contains(err.Error(), "app.Remote") {
		t.Fatalf("incomplete behavior check: %v", err)
	}
	if err := (proveOptions{}).checkBindings(p, "source"); err != nil {
		t.Fatalf("optional behavior rejected: %v", err)
	}
	p.MissingBehaviors = nil
	p.Unbound = []string{"app.Job"}
	if err := opts.checkBindings(p, "source"); err != nil {
		t.Fatalf("abstract-only contract rejected: %v", err)
	}
	opts.requireBindings = true
	if err := opts.checkBindings(p, "source"); err == nil {
		t.Fatal("behavior contract counted as generated binding")
	}
}

func TestRefinementFlags(t *testing.T) {
	for _, tc := range []struct {
		flags []string
		ok    bool
	}{
		{nil, true},
		{[]string{"--refinement", "proofs/Program.lean", "--require-behavior", "--check-evidence", "verified"}, true},
		{[]string{"--refinement="}, false},
		{[]string{"--decisions="}, false},
		{[]string{"--decisions", "a", "--decisions", "b"}, false},
		{[]string{"--decisions", "proofs", "--refinement", "proofs/App.lean"}, true},
		{[]string{"--check-evidence= "}, false},
		{[]string{"--check-evidence", "a", "--check-evidence", "b"}, false},
		{[]string{"--refinement", "first.lean", "--refinement", "second.lean"}, false},
	} {
		cmd := newProveCmd()
		if err := cmd.ParseFlags(tc.flags); (err == nil) != tc.ok {
			t.Errorf("%s %q: %v", cmd.Name(), tc.flags, err)
		}
	}
}

func TestApplicationQualityDoesNotEnableProofs(t *testing.T) {
	cmd := newVerifyCmd()
	if enabled, err := cmd.Flags().GetBool("strict-auth"); err != nil || enabled {
		t.Fatalf("expected opt-in strict authorization: enabled=%v, err=%v", enabled, err)
	}
	if err := cmd.ParseFlags([]string{
		"--dir", "app", "--target", "fullstack", "--db", "sqlite", "--out", "out/app",
		"--strict-tools", "--strict-auth", "--check-drift",
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"strict-tools", "strict-auth", "check-drift"} {
		if enabled, err := cmd.Flags().GetBool(name); err != nil || !enabled {
			t.Errorf("missing application check --%s: %v", name, err)
		}
	}
	if help := cmd.UsageString(); strings.Contains(help, "Lean") || strings.Contains(help, "proof") {
		t.Fatalf("application verification advertises proof tooling: %s", help)
	}
}

func TestVerifyRejectsProofFlags(t *testing.T) {
	for _, arg := range []string{
		"--prove", "--proof-out=model.lean", "--evidence-out=results", "--check-evidence=results",
		"--refinement=Program.lean", "--decisions=bindings", "--require-behavior",
		"--require-traces", "--require-bindings", "--require-pipeline", "--traces=run.json",
	} {
		if err := newVerifyCmd().ParseFlags([]string{arg}); err == nil || !strings.Contains(err.Error(), "unknown flag") {
			t.Errorf("verify must reject %s as an unknown flag, got %v", arg, err)
		}
	}
}

func TestProveMaintenanceCommand(t *testing.T) {
	root := NewRootCommand()
	cmd, _, err := root.Find([]string{"prove"})
	if err != nil || cmd.Name() != "prove" || !cmd.Hidden {
		t.Fatalf("missing hidden framework command: %v", err)
	}
	if help := root.UsageString(); strings.Contains(help, "prove") || !strings.Contains(help, "verify") {
		t.Fatalf("unexpected application command list: %s", help)
	}
	if err := cmd.ParseFlags([]string{
		"--generated=build", "--peer=other", "--require-bindings", "--require-behavior", "--require-pipeline",
		"--traces=run.json", "--evidence-out=results", "--out=model.lean",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTraceFlags(t *testing.T) {
	for _, args := range [][]string{{"--traces="}, {"--traces", "a", "--traces", "b"}} {
		if err := newProveCmd().ParseFlags(args); err == nil {
			t.Fatalf("accepted ambiguous trace input %v", args)
		}
	}
	if err := newProveCmd().ParseFlags([]string{"--traces", "run.json"}); err != nil {
		t.Fatal(err)
	}
}

func TestDecisionInputs(t *testing.T) {
	for _, opts := range []proveOptions{
		{decisions: "proofs"},
		{decisions: "proofs", refinement: "app.lean", input: "contract.binpb"},
		{decisions: "proofs", refinement: "app.lean", peer: "another"},
	} {
		if err := opts.validateDecisions(); err == nil {
			t.Errorf("accepted unbound decision proof: %+v", opts)
		}
	}
}
