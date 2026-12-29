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

func TestRefinementScope(t *testing.T) {
	module := []byte("import Application\n")
	for _, names := range [][]string{nil, {"bad»name"}, {"svc\n--"}} {
		if _, err := (&Proof{BehaviorServices: names}).WithRefinement(module); err == nil {
			t.Fatalf("accepted invalid scope %v", names)
		}
	}
	p := sample(t, "behavior")
	if _, err := p.WithRefinement([]byte(" ")); err == nil {
		t.Fatal("accepted empty source")
	}
	first, err := p.WithRefinement(module)
	if err != nil {
		t.Fatal(err)
	}
	module[0] = 'X'
	second, err := p.WithRefinement(module)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first.Source, second.Source) || bytes.Equal(first.Source, p.Source) ||
		bytes.Contains(first.Source, []byte("import Application")) || first.refinement.module[0] != 'i' {
		t.Fatal("authored code must be snapshotted separately and bound by the certificate")
	}
	if _, err := first.WithRefinement(module); err == nil {
		t.Fatal("silently replaced the proof input")
	}
	if err := first.Bind(Evidence{}); err == nil || !strings.Contains(err.Error(), "before attaching") {
		t.Fatalf("regenerated the certificate after refinement: %v", err)
	}
}

func jobModule(t *testing.T) []byte {
	t.Helper()
	job, err := os.ReadFile("../../formal/lean/tests/Job.lean")
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestRefinementEvidence(t *testing.T) {
	job := jobModule(t)
	model := sample(t, "behavior")
	proof, err := model.WithRefinement(job)
	if err != nil {
		t.Fatal(err)
	}
	files, marker, err := proof.auditFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["Implementation.lean"], job) ||
		!bytes.Contains(files["RefinementCheck.lean"], []byte("Refinements.«behavior.v1.JobService»")) {
		t.Fatal("missing job implementation or obligations")
	}
	project, err := fs.Sub(formal.FS, "lean")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "verified")
	if err := exportEvidence(dir, project, files, marker); err != nil {
		t.Fatal(err)
	}
	if err := proof.MatchEvidence(dir); err != nil {
		t.Fatal(err)
	}
	if err := model.MatchEvidence(dir); err == nil {
		t.Fatal("ignored changed verification scope")
	}
	for _, name := range []string{"Implementation.lean", "RefinementCheck.lean"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("import Application\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := proof.MatchEvidence(dir); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("accepted changed %s: %v", name, err)
		}
		if err := os.WriteFile(path, files[name], 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Even removal of BOTH files cannot suppress the pinned replay step.
	for _, name := range []string{"Implementation.lean", "RefinementCheck.lean"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := proof.MatchEvidence(dir); err == nil {
		t.Fatal("accepted missing implementation")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("replay needs sh")
	}
	out, err := exec.Command("sh", filepath.Join(dir, "replay.sh")).CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("Implementation.lean")) {
		t.Fatalf("replay must require implementation before building: %v\n%s", err, out)
	}
}

// Reuse the real behavior fixture and Application.olean from TestLeanCertificates.
func testRefinementModule(t *testing.T, p *Proof, dir string, run func(...string) (string, error)) {
	t.Helper()
	job := jobModule(t)
	for _, tc := range []struct{ name, from, to, rejection string }{
		{"valid job", "", "", ""},
		{"missing binding", "Refinements.«behavior.v1.JobService»", "Refinements.other", "JobService"},
		{"missing replay", "Replays.«behavior.v1.JobService»", "Replays.other", "Replays"},
		{"unrealized start", "Job.witnesses (by decide", "(Job.witnesses.drop 1) (by decide", "decide"},
		{"illegal step", "(.running n) .retry (.queued (n+1))", "(.running n) .retry .cancelled", "case retry"},
		{"unused private axiom", "namespace Job", "namespace Job\nprivate axiom invalid : False", "unexpected axiom dependencies"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := string(job)
			if tc.from != "" {
				if strings.Count(source, tc.from) != 1 {
					t.Fatalf("invalid mutation %q", tc.from)
				}
				source = strings.Replace(source, tc.from, tc.to, 1)
			}
			bound, err := p.WithRefinement([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			for name, data := range map[string][]byte{"Implementation.lean": bound.refinement.module, "RefinementCheck.lean": bound.refinement.checks} {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			out, err := run("env", "lean", "-o", ".lake/build/lib/lean/Implementation.olean", "Implementation.lean")
			if err == nil {
				out, err = run("env", "lean", "RefinementCheck.lean")
			}
			if tc.rejection == "" {
				if err != nil || !strings.Contains(out, "SfCore checked ") {
					t.Fatalf("refinement not verified: %v\n%s", err, out)
				}
			} else if err == nil || !strings.Contains(out, tc.rejection) {
				t.Fatalf("expected %q, got %v\n%s", tc.rejection, err, out)
			}
		})
	}
}
