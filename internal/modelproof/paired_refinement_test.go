package modelproof

import (
	"bytes"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func pairedJob(t *testing.T) *Proof {
	t.Helper()
	// Model the same pipeline bindings on both targets and reuse the
	// single-target JobService implementation without changing its imports.
	pipeline, job := sample(t, "pipeline").Contract, sample(t, "behavior").Contract
	fds := pipeline.Descriptors
	for _, f := range job.Descriptors.File {
		if job.Files[f.GetName()] {
			fds.File = append(fds.File, f)
		}
	}
	g, err := GenerateForInputs(fds, goLang, func(name string) bool { return pipeline.Files[name] || job.Files[name] })
	if err != nil {
		t.Fatal(err)
	}
	n, err := g.Retarget(v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*Proof{g, n} {
		if err := p.Bind(Evidence{Web: p == n, Backend: fds.File, Routes: p.Contract.Routes}); err != nil {
			t.Fatal(err)
		}
	}
	pair, err := Pair(n, g)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func TestPairedRefinement(t *testing.T) {
	pair := pairedJob(t)
	proof, err := pair.WithRefinement(jobModule(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(proof.Source, []byte("namespace Application\nexport Go.Application (behaviors behaviorsChecked)")) ||
		!bytes.Contains(proof.refinement.checks, []byte("theorem sameContracts : Go.Application.behaviors = Node.Application.behaviors")) ||
		!bytes.Contains(proof.refinement.checks, []byte("Refinements.«behavior.v1.JobService»")) ||
		!bytes.Contains(proof.refinement.checks, []byte("theorem conforms0 : cell0.Conforms")) {
		t.Fatal("paired refinement must compare both contracts and expose the same JobService binding")
	}
}
