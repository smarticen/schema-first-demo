package modelproof

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"text/template"

	"google.golang.org/protobuf/reflect/protoreflect"
)

//go:embed refinement.lean.tmpl
var refinementSource string

var refinementChecks = template.Must(template.New("RefinementCheck").Parse(refinementSource))

type refinement struct {
	module, checks []byte
}

// WithRefinement binds an explicitly trusted Lean module to the final source
// snapshot. Keep authored code out of the generated Application module and
// its independent input checks. Only the separate obligations import it.
func (p *Proof) WithRefinement(module []byte) (*Proof, error) {
	if p.refinement != nil {
		return nil, fmt.Errorf("refinement already attached")
	}
	if len(bytes.TrimSpace(module)) == 0 {
		return nil, fmt.Errorf("empty Lean implementation module")
	}
	if len(p.BehaviorServices) == 0 {
		return nil, fmt.Errorf("refinement requires at least one input cell with a behavior contract")
	}
	for _, name := range p.BehaviorServices {
		// Used as a quoted Lean identifier as well as a string literal.
		if !protoreflect.FullName(name).IsValid() {
			return nil, fmt.Errorf("invalid refinement service %q", name)
		}
	}
	paired := len(p.observations) == 2
	var checks bytes.Buffer
	if err := refinementChecks.Execute(&checks, struct {
		Services       []string
		Paired, Traces bool
	}{p.BehaviorServices, paired, p.traces != nil}); err != nil {
		return nil, err
	}
	result := *p
	result.refinement = &refinement{module: bytes.Clone(module), checks: checks.Bytes()}
	// Bind --out and --check to both files, without embedding a local path.
	result.Source = fmt.Appendf(bytes.Clone(p.Source),
		"\n-- Implementation.lean SHA-256 %x\n-- RefinementCheck.lean SHA-256 %x\n",
		sha256.Sum256(module), sha256.Sum256(checks.Bytes()))
	if paired {
		// A paired certificate has two namespaces. Supply the same stable
		// interface to the implementation and check equality in the next module.
		result.Source = append(result.Source, "\nnamespace Application\nexport Go.Application (behaviors behaviorsChecked)\nend Application\n"...)
	}
	return &result, nil
}
