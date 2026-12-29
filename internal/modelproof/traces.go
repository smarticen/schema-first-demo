package modelproof

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"
	"unicode/utf8"
)

//go:embed traces.lean.tmpl
var traceSource string

var traceProof = template.Must(template.New("BusinessTraces").Parse(traceSource))

type traceStep struct{ Source, Event, Target string }
type execution struct {
	Service, ID string
	Steps       []traceStep
}

// Each object has a closed, case-sensitive set of keys. Reject duplicates
// before the JSON library can merge two different observations.
func requiredFields(data []byte, fields map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || fields[key] == nil {
			return fmt.Errorf("unexpected or duplicate JSON field %q", key)
		}
		if err := d.Decode(fields[key]); err != nil {
			return fmt.Errorf("JSON field %s: %w", key, err)
		}
		delete(fields, key)
	}
	if len(fields) > 0 {
		return fmt.Errorf("missing JSON fields")
	}
	return nil
}

func (s *traceStep) UnmarshalJSON(data []byte) error {
	return requiredFields(data, map[string]any{"source": &s.Source, "event": &s.Event, "target": &s.Target})
}

func (t *execution) UnmarshalJSON(data []byte) error {
	return requiredFields(data, map[string]any{"service": &t.Service, "id": &t.ID, "steps": &t.Steps})
}

// TraceSummary counts observations, not possible executions.
type TraceSummary struct {
	Executions, Steps, Edges int
}

type traceReport struct {
	raw []byte
	TraceSummary
}

func (p *Proof) TraceSummary() TraceSummary {
	if p.traces == nil {
		return TraceSummary{}
	}
	return p.traces.TraceSummary
}

// Diagnose the first bad step before invoking Lean. The kernel separately
// checks every ordered path and coverage against the original behavior rows.
func (p *Proof) validateTraces(traces []execution) (TraceSummary, error) {
	summary := TraceSummary{Executions: len(traces)}
	coverage := make(map[string]map[traceStep]bool)
	for _, name := range p.BehaviorServices {
		edges := make(map[traceStep]bool)
		for _, edge := range p.Contract.ByName[name].Cell.GetBehavior().GetTransitions() {
			edges[traceStep{edge.Source, edge.Event, edge.Target}] = false
		}
		coverage[name] = edges
		summary.Edges += len(edges)
	}
	seen := make(map[[2]string]bool)
	for i, t := range traces {
		edges, ok := coverage[t.Service]
		if !ok {
			return summary, fmt.Errorf("trace %d: no input behavior for %q", i, t.Service)
		}
		key := [2]string{t.Service, t.ID}
		if t.ID == "" || strings.TrimSpace(t.ID) != t.ID || seen[key] || len(t.Steps) == 0 {
			return summary, fmt.Errorf("%s trace %q: expected a unique nonblank ID and at least one step", t.Service, t.ID)
		}
		seen[key] = true
		state := p.Contract.ByName[t.Service].Cell.GetBehavior().Initial
		for j, s := range t.Steps {
			if s.Source != state {
				return summary, fmt.Errorf("%s trace %q step %d: expected source %q, got %q", t.Service, t.ID, j, state, s.Source)
			}
			if _, ok := edges[s]; !ok {
				return summary, fmt.Errorf("%s trace %q step %d: undeclared edge %q --%q--> %q", t.Service, t.ID, j, state, s.Event, s.Target)
			}
			state = s.Target
			edges[s] = true
			summary.Steps++
		}
	}
	for _, name := range p.BehaviorServices {
		if len(coverage[name]) == 0 {
			return summary, fmt.Errorf("%s has no observable transitions", name)
		}
		for _, edge := range p.Contract.ByName[name].Cell.GetBehavior().Transitions {
			if !coverage[name][traceStep{edge.Source, edge.Event, edge.Target}] {
				return summary, fmt.Errorf("%s missing observed edge %q --%q--> %q", name, edge.Source, edge.Event, edge.Target)
			}
		}
	}
	return summary, nil
}

// WithTraces pins a language-independent observation before any trusted
// implementation is attached. Only string literals cross into the Lean terms.
func (p *Proof) WithTraces(raw []byte) (*Proof, error) {
	if p.traces != nil || p.refinement != nil {
		return nil, fmt.Errorf("attach traces once, before attaching a refinement")
	}
	if len(p.BehaviorServices) == 0 {
		return nil, fmt.Errorf("traces require at least one input behavior")
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("invalid UTF-8 in behavior traces")
	}
	var traces []execution
	if err := json.Unmarshal(raw, &traces); err != nil {
		return nil, fmt.Errorf("behavior trace JSON: %w", err)
	}
	summary, err := p.validateTraces(traces)
	if err != nil {
		return nil, err
	}
	rows := list(traces, func(t execution) string {
		steps := list(t.Steps, func(e traceStep) string {
			return fmt.Sprintf("⟨%s,%s,%s⟩", literal(e.Source), literal(e.Event), literal(e.Target))
		})
		return fmt.Sprintf("⟨%s,%s,%s⟩", literal(t.Service), literal(t.ID), steps)
	})
	var out bytes.Buffer
	out.Write(p.Source)
	err = traceProof.Execute(&out, struct {
		Rows   string
		Digest [32]byte
		Paired bool
	}{rows, sha256.Sum256(raw), len(p.observations) == 2})
	if err != nil {
		return nil, err
	}
	result := *p
	result.traces = &traceReport{bytes.Clone(raw), summary}
	result.Source = out.Bytes()
	return &result, nil
}
