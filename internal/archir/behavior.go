package archir

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// validateBehavior checks the control graph, independently of the cell's
// storage layout. Different outcomes of the same event are permitted.
func validateBehavior(b *v2.BehaviorSpec) error {
	valid := func(s string) bool { return s != "" && strings.TrimSpace(s) == s }
	states := map[string]bool{}
	for _, s := range b.States {
		if !valid(s) || states[s] {
			return fmt.Errorf("invalid or duplicate state %q", s)
		}
		states[s] = true
	}
	if !states[b.Initial] {
		return fmt.Errorf("undeclared initial state %q", b.Initial)
	}
	terminal := map[string]bool{}
	for _, s := range b.Terminal {
		if !states[s] || terminal[s] {
			return fmt.Errorf("undeclared or duplicate terminal state %q", s)
		}
		terminal[s] = true
	}

	next := map[string][]string{}
	seen := map[[3]string]bool{}
	for i, t := range b.Transitions {
		src, event, dst := t.GetSource(), t.GetEvent(), t.GetTarget()
		key := [3]string{src, event, dst}
		switch {
		case !states[src] || !states[dst]:
			return fmt.Errorf("transition %d (%q -> %q) references an undeclared state", i, src, dst)
		case !valid(event):
			return fmt.Errorf("transition %d has an invalid event %q", i, event)
		case terminal[src]:
			return fmt.Errorf("terminal state %q has an outgoing transition", src)
		case seen[key]:
			return fmt.Errorf("duplicate transition %q", key)
		}
		seen[key] = true
		next[src] = append(next[src], dst)
	}
	reached := map[string]bool{b.Initial: true}
	todo := []string{b.Initial}
	for i := 0; i < len(todo); i++ {
		for _, dst := range next[todo[i]] {
			if !reached[dst] {
				reached[dst] = true
				todo = append(todo, dst)
			}
		}
	}
	for _, s := range b.States {
		if !reached[s] {
			return fmt.Errorf("unreachable state %q", s)
		}
		if !terminal[s] && len(next[s]) == 0 {
			return fmt.Errorf("state %q has no outgoing transition and is not terminal", s)
		}
	}
	return nil
}

// HasGoBehavior is shared by Go projection and capability reporting. Deployment
// filtering is performed by the backend before selecting local cells.
func (c *Cell) HasGoBehavior() bool {
	return c.Behavior != nil && c.IsInput() && c.CodegenBoundary != v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
}
