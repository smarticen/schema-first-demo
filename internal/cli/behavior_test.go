package cli

import (
	"strings"
	"testing"

	"schema-first-demo/internal/modelproof"

	"github.com/spf13/cobra"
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
	for _, command := range []func() *cobra.Command{newProveCmd, newVerifyCmd} {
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
			cmd := command()
			if err := cmd.ParseFlags(tc.flags); (err == nil) != tc.ok {
				t.Errorf("%s %q: %v", cmd.Name(), tc.flags, err)
			}
		}
	}
}

func TestVerifyProofInputs(t *testing.T) {
	for _, opts := range []VerifyOptions{
		{}, {Refinement: "Program.lean"}, {CheckEvidence: "archive"}, {RequireTraces: true},
		{Refinement: "Program.lean", Decisions: "proofs", CheckEvidence: "archive", RequireBehavior: true, RequireTraces: true},
	} {
		proof, enabled := opts.proofOptions("source", "build")
		if enabled != (opts != (VerifyOptions{})) || proof.dir != "source" || proof.generated != "build" ||
			proof.refinement != opts.Refinement || proof.decisions != opts.Decisions || proof.checkEvidence != opts.CheckEvidence ||
			proof.requireBehavior != opts.RequireBehavior {
			t.Errorf("verify options %+v gave enabled=%v, proof=%+v", opts, enabled, proof)
		}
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
	if err := newVerifyCmd().ParseFlags([]string{"--require-traces"}); err != nil {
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
