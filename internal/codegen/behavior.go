package codegen

import (
	"fmt"
	"strings"
	"unicode"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// GoBehavior is the control graph alone. Persistence, event choice and effects
// stay with the caller, independently of the worker's concurrency model.
type GoBehavior struct {
	Resource, Initial string
	States, Events    []GoBehaviorLabel
	Transitions       []GoBehaviorTransition
}

type GoBehaviorLabel struct {
	Name, Value string
}

type GoBehaviorTransition struct {
	*v2.TransitionSpec
	Choice bool
}

// Labels can contain arbitrary punctuation, mixed case or Unicode. Preserve
// the wire spelling and disambiguate constants without restricting the schema.
func behaviorLabels(prefix string, values []string) []GoBehaviorLabel {
	seen, used := map[string]bool{}, map[string]bool{}
	var out []GoBehaviorLabel
	for _, v := range values {
		if seen[v] {
			continue
		}
		seen[v] = true
		var b strings.Builder
		b.WriteString(prefix)
		upper := true
		for _, r := range v {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				upper = true
				continue
			}
			if upper {
				r = unicode.ToUpper(r)
			}
			b.WriteRune(r)
			upper = false
		}
		name := b.String()
		for i := 2; used[name]; i++ {
			name = fmt.Sprintf("%s_%d", b.String(), i)
		}
		used[name] = true
		out = append(out, GoBehaviorLabel{name, v})
	}
	return out
}

func (p *ProjectModel) GoBehaviors() ([]GoBehavior, error) {
	var out []GoBehavior
	seen := map[string]string{}
	for _, s := range p.Services {
		if s.Cell == nil || !s.Cell.HasGoBehavior() {
			continue
		}
		if prev, found := seen[s.Resource]; found {
			return nil, fmt.Errorf("services %s and %s both generate %sStep", prev, s.FullName, s.Resource)
		}
		seen[s.Resource] = s.FullName
		spec := s.Cell.Behavior
		counts := map[[2]string]int{}
		var events []string
		for _, edge := range spec.Transitions {
			counts[[2]string{edge.Source, edge.Event}]++
			events = append(events, edge.Event)
		}
		b := GoBehavior{
			Resource: s.Resource, Initial: spec.Initial,
			States: behaviorLabels(s.Resource+"State", spec.States),
			Events: behaviorLabels(s.Resource+"Event", events),
		}
		for _, edge := range spec.Transitions {
			b.Transitions = append(b.Transitions, GoBehaviorTransition{edge, counts[[2]string{edge.Source, edge.Event}] > 1})
		}
		out = append(out, b)
	}
	return out, nil
}
