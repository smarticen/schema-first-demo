package modelproof

import (
	"bytes"
	_ "embed"
	"fmt"
	"slices"
	"text/template"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

//go:embed paired.lean.tmpl
var pairedSource string

//go:embed paired_obligations.lean.tmpl
var pairedRequirements string

// Use the complete single-target proofs and independent obligation checks.
// Never concatenate user-supplied proof files or rewrite identifiers in data.
var (
	pairedApplication = template.Must(template.Must(application.Clone()).New("Pair").Parse(pairedSource))
	pairedChecks      = template.Must(template.Must(obligations.Clone()).New("PairChecks").Parse(pairedRequirements))
)

// Retarget projects the same descriptor snapshot and plugin input selection
// again. FileToGenerate is absent for all-descriptor proofs.
func (p *Proof) Retarget(lang v2.TargetLanguage) (*Proof, error) {
	if p.refinement != nil || p.traces != nil {
		return nil, fmt.Errorf("retarget before attaching traces or a refinement")
	}
	var include func(string) bool
	if len(p.data.Inputs) != 0 {
		include = func(path string) bool { return p.Contract.Files[path] }
	}
	other, err := GenerateForSnapshot(p.Contract.Descriptors, p.snapshot, lang, include)
	if err != nil {
		return nil, err
	}
	return other, other.SetInputs(p.entries)
}

// Pair constructs a single recheckable module. Both actual projects must
// implement the same local roles. Mixed deployments where each target
// deliberately hosts different services need separate application proofs.
func Pair(first, second *Proof) (*Proof, error) {
	if first.refinement != nil || second.refinement != nil || first.traces != nil || second.traces != nil {
		return nil, fmt.Errorf("pair observations before attaching traces or a refinement")
	}
	g, n := first, second
	if g.Contract.Target == v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT {
		g, n = n, g
	}
	if g.Contract.Target != v2.TargetLanguage_TARGET_LANGUAGE_GO || n.Contract.Target != v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT {
		return nil, fmt.Errorf("paired proof requires Go (go or fullstack) and TypeScript backends")
	}
	if g.data.Digest != n.data.Digest || !bytes.Equal(g.snapshot, n.snapshot) || !slices.Equal(g.data.Inputs, n.data.Inputs) || !slices.Equal(g.entries, n.entries) {
		return nil, fmt.Errorf("paired proof requires the same descriptor set and plugin inputs")
	}
	if g.data.Server == "" || n.data.Server == "" || !n.data.Web {
		return nil, fmt.Errorf("paired proof requires observations from both generated backends")
	}
	if g.data.Catalog != n.data.Catalog {
		return nil, fmt.Errorf("the two targets do not host the same services and work units, check explicit deployment languages")
	}
	if g.data.Server == "[]" && g.data.Mailboxes == "[]" && g.data.Workers == "[]" && len(g.Pipelines) == 0 {
		return nil, fmt.Errorf("paired proof requires at least one registered RPC, mailbox, standalone stage or pipeline")
	}
	data := struct{ Go, Node projection }{g.data, n.data}
	data.Node.Raw = "Go.Application.rawInput"
	var module, checks bytes.Buffer
	if err := pairedApplication.Execute(&module, data); err != nil {
		return nil, err
	}
	if err := pairedChecks.Execute(&checks, data); err != nil {
		return nil, err
	}
	// Preserve the common application summary for the CLI.
	p := *g
	p.observations = slices.Concat(g.observations, n.observations)
	p.Source, p.obligations = module.Bytes(), checks.Bytes()
	return &p, nil
}
