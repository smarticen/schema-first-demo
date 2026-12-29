package archir

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func TestBehavior(t *testing.T) {
	b := &v2.BehaviorSpec{
		States: []string{"a", "b"}, Initial: "a", Terminal: []string{"b"},
		Transitions: []*v2.TransitionSpec{
			{Source: "a", Event: "run", Target: "a"},
			{Source: "a", Event: "run", Target: "b"},
		},
	}
	for _, tc := range []struct {
		want   string
		change func(*v2.BehaviorSpec)
	}{
		{"", func(b *v2.BehaviorSpec) {}},
		{"initial", func(b *v2.BehaviorSpec) { b.Initial = "unknown" }},
		{"duplicate state", func(b *v2.BehaviorSpec) { b.States = append(b.States, "b") }},
		{"terminal state", func(b *v2.BehaviorSpec) { b.Terminal = append(b.Terminal, "b") }},
		{"outgoing transition", func(b *v2.BehaviorSpec) { b.Terminal = nil }},
		{"unreachable", func(b *v2.BehaviorSpec) { b.Transitions = b.Transitions[:1] }},
		{"terminal state", func(b *v2.BehaviorSpec) { b.Transitions[0].Source = "b" }},
		{"invalid event", func(b *v2.BehaviorSpec) { b.Transitions[0].Event = " " }},
		{"invalid event", func(b *v2.BehaviorSpec) { b.Transitions[0].Event = "attempt\u3000" }},
		{"undeclared state", func(b *v2.BehaviorSpec) { b.Transitions[0].Target = "unknown" }},
		{"duplicate transition", func(b *v2.BehaviorSpec) { b.Transitions = append(b.Transitions, b.Transitions[0]) }},
	} {
		fds := deploymentFDS()
		spec := proto.CloneOf(b)
		tc.change(spec)
		proto.SetExtension(fds.File[0].Service[0].Options, v2.E_Cell, &v2.CellOptions{Behavior: spec})
		a, err := Build(fds)
		if tc.want != "" {
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		} else if err != nil || !proto.Equal(a.CellByFullName["demo.Reader"].Behavior, spec) || a.CellByFullName["demo.Writer"].Behavior != nil {
			t.Fatalf("bad behavior projection: %v", err)
		}
	}
}
