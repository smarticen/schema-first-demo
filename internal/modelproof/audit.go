package modelproof

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"text/template"
)

//go:embed audit.lean.tmpl
var auditSource string

var audit = template.Must(template.New("Audit").Parse(auditSource))

// SetInputs binds the independently enumerated API module (or the explicit
// descriptor-set selection) to the proof. Keep it separate from the
// semantic reader's map and from the strings used to render Lean.
func (p *Proof) SetInputs(entries []string) error {
	names := slices.Sorted(slices.Values(entries))
	if len(names) == 0 || names[0] == "" || !slices.Equal(names, p.entries) ||
		!slices.Equal(names, slices.Sorted(maps.Keys(p.Contract.Files))) {
		return fmt.Errorf("FileToGenerate mismatch: requested %q, descriptor selection %q, application %q", names, p.entries, slices.Sorted(maps.Keys(p.Contract.Files)))
	}
	for _, name := range names {
		if !p.Contract.Files[name] {
			return fmt.Errorf("FileToGenerate input %q omitted from application", name)
		}
	}
	p.entries = names
	return nil
}

type inputAudit struct {
	Source    string
	AllInputs bool
	Traces    bool
	Views     []auditView
	Count     int
}

type auditView struct {
	Namespace, File, Challenge, Faults string
	Go, Node, Web, SDK, Connect        bool
}

// Only fixed, framework-controlled names are used by auditSource. The
// independent reader receives unmodified binary and JSON files as data.
func (p *Proof) auditFiles() (map[string][]byte, string, error) {
	if len(p.snapshot) == 0 || len(p.obligations) == 0 {
		return nil, "", fmt.Errorf("missing original Protobuf bytes or proof obligations")
	}
	entries, err := json.Marshal(p.entries)
	if err != nil {
		return nil, "", err
	}
	files := map[string][]byte{
		"descriptor.binpb": p.snapshot,
		"reference.binpb":  optionReference(),
		"entries.json":     entries,
		"Application.lean": p.Source,
	}
	scope := inputAudit{Source: "Application", AllInputs: len(p.data.Inputs) == 0}
	paired := len(p.observations) == 2
	if paired {
		scope.Source = "Go.Application"
	}
	if len(p.observations) > 2 || (len(p.observations) == 0) != (p.data.Server == "") {
		return nil, "", fmt.Errorf("missing or ambiguous runtime observations")
	}
	for _, o := range p.observations {
		v := auditView{Namespace: "Application", File: "client.json", Challenge: "client-wire.json", Faults: "client", Go: !o.typescript, Node: o.typescript, Web: o.web, Connect: o.connect, SDK: o.sdk}
		if paired {
			if v.Node {
				v.Namespace = "Node.Application"
			} else {
				v.Namespace = "Go.Application"
			}
		}
		if v.Go {
			if len(o.project) == 0 {
				return nil, "", fmt.Errorf("missing raw Go observation")
			}
			files["go.json"] = o.project
			files["go-runtime.txt"] = o.runtime
			scope.Count++
		}
		if v.Web {
			if v.Node {
				v.File, v.Challenge = "node.json", "node-wire.json"
				v.Faults = "backend"
			}
			if len(o.node) == 0 || len(o.wire) == 0 {
				return nil, "", fmt.Errorf("missing raw TypeScript observation")
			}
			files[v.File], files[v.Challenge] = o.node, o.wire
			scope.Count++
		}
		scope.Views = append(scope.Views, v)
	}
	if p.traces != nil {
		files["behavior-traces.json"] = p.traces.raw
		scope.Traces = true
	}
	var program bytes.Buffer
	program.Write(p.obligations)
	if err := audit.Execute(&program, scope); err != nil {
		return nil, "", err
	}
	files["Obligations.lean"] = program.Bytes()
	if p.refinement != nil {
		files["Implementation.lean"] = p.refinement.module
		files["RefinementCheck.lean"] = p.refinement.checks
	}
	if p.decisions != nil {
		maps.Copy(files, p.decisions.files)
	}
	return files, fmt.Sprintf("Checked original Protobuf bytes and %d raw probe report(s).", scope.Count), nil
}
