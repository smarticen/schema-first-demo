package modelproof

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"unicode/utf8"
)

// Decision is produced only by a trusted source adapter. Body is the closed
// Lean term (with positional parameters x0, x1, ...) derived by the adapter.
// Never accept terms or Lean types from a project manifest or saved report.
type Decision struct {
	Service, Function string
	Params            []string
	Result, Body      string
}

// DecisionInput retains the original application files for review. File
// names are JSON keys, never paths interpreted by the evidence writer.
type DecisionInput struct {
	Adapter   string
	Manifest  []byte
	Sources   map[string][]byte
	Functions []Decision
}

type decisionProof struct {
	count int
	files map[string][]byte
}

//go:embed decisions.lean.tmpl
var decisionSource string

var decisionTemplates = template.Must(template.New("decisions").Parse(decisionSource))
var decisionName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

type decisionRow struct {
	Decision
	Input string
	Args  []string
}

func (p *Proof) decisionRows(in DecisionInput) ([]decisionRow, error) {
	if len(in.Manifest) == 0 || in.Adapter == "" || len(in.Sources) == 0 {
		return nil, fmt.Errorf("missing business source evidence")
	}
	var m DecisionManifest
	if err := json.Unmarshal(in.Manifest, &m); err != nil {
		return nil, fmt.Errorf("decision manifest: %w", err)
	}
	if len(m.Bindings) != len(in.Functions) {
		return nil, fmt.Errorf("decision function count does not match manifest")
	}
	seen, covered := map[string]bool{}, map[string]bool{}
	var rows []decisionRow
	for i, d := range in.Functions {
		if b := m.Bindings[i]; b.Service != d.Service || b.Function != d.Function {
			return nil, fmt.Errorf("decision %d does not match manifest", i)
		}
		if !slices.Contains(p.BehaviorServices, d.Service) {
			return nil, fmt.Errorf("no declared behavior for %q", d.Service)
		}
		if !decisionName.MatchString(d.Function) || seen[d.Function] {
			return nil, fmt.Errorf("expected distinct decision function names, got %q", d.Function)
		}
		seen[d.Function], covered[d.Service] = true, true
		if len(d.Params) == 0 || d.Body == "" {
			return nil, fmt.Errorf("missing parameters or body for %q", d.Function)
		}
		for _, typ := range append(slices.Clone(d.Params), d.Result) {
			switch typ {
			case "Int", "String", "UInt64", "Bool":
			default:
				return nil, fmt.Errorf("unsupported decision type %q", typ)
			}
		}
		row := decisionRow{Decision: d, Input: "(" + strings.Join(d.Params, " × ") + ")"}
		for i := range d.Params {
			arg := "x" + strings.Repeat(".2", i)
			if i+1 != len(d.Params) {
				arg += ".1"
			}
			row.Args = append(row.Args, arg)
		}
		rows = append(rows, row)
	}
	for _, name := range p.BehaviorServices {
		if !covered[name] {
			return nil, fmt.Errorf("no decision function for %s", name)
		}
	}
	return rows, nil
}

// WithDecisions binds the entire translation to its input bytes. Compile
// the independent specification before Code.lean exists as a Lean module.
func (p *Proof) WithDecisions(in DecisionInput, rules, agreement []byte) (*Proof, error) {
	if p.refinement == nil || p.decisions != nil || len(bytes.TrimSpace(rules)) == 0 || len(bytes.TrimSpace(agreement)) == 0 {
		return nil, fmt.Errorf("decisions require one refinement, rule module and agreement proof")
	}
	rows, err := p.decisionRows(in)
	if err != nil {
		return nil, err
	}
	snapshot, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		"business-source.json": snapshot, "Rules.lean": bytes.Clone(rules), "Decisions.lean": bytes.Clone(agreement),
	}
	// JSON has no literal control characters. Escape its quotes and
	// backslashes once more for a single Lean string, preserving UTF-8.
	data := struct {
		Functions []decisionRow
		Snapshot  string
	}{rows, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(string(snapshot))}
	for _, name := range []string{"Code", "RuleCheck", "DecisionCheck"} {
		var out bytes.Buffer
		if err := decisionTemplates.ExecuteTemplate(&out, name, data); err != nil {
			return nil, err
		}
		files[name+".lean"] = out.Bytes()
	}
	result := *p
	result.decisions = &decisionProof{count: len(rows), files: files}
	result.Source = bytes.Clone(p.Source)
	for _, name := range []string{"business-source.json", "Rules.lean", "RuleCheck.lean", "Code.lean", "Decisions.lean", "DecisionCheck.lean"} {
		result.Source = fmt.Appendf(result.Source, "-- %s SHA-256 %x\n", name, sha256.Sum256(files[name]))
	}
	return &result, nil
}

func (p *Proof) DecisionCount() int {
	if p.decisions == nil {
		return 0
	}
	return p.decisions.count
}

// DecisionManifest selects existing declarations, never Lean terms or file paths.
type DecisionManifest struct {
	Package  string
	Bindings []DecisionBinding
}

type DecisionBinding struct {
	Service, Function, Caller, Use string
}

func (b *DecisionBinding) UnmarshalJSON(raw []byte) error {
	return requiredFields(raw, map[string]any{
		"service": &b.Service, "function": &b.Function, "caller": &b.Caller, "use": &b.Use,
	})
}

func (m *DecisionManifest) UnmarshalJSON(raw []byte) error {
	if !utf8.Valid(raw) {
		return fmt.Errorf("invalid UTF-8 in decision manifest")
	}
	return requiredFields(raw, map[string]any{"package": &m.Package, "bindings": &m.Bindings})
}
