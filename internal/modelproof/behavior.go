package modelproof

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/types/descriptorpb"
)

// Preserve descriptor order so Lean can compare the entire list directly
// with its independent read. Use the checked IR for the actual witnesses.
func behaviorRows(a *archir.Architecture, fds *descriptorpb.FileDescriptorSet) (string, []string) {
	var cells []*archir.Cell
	var services []string
	for _, f := range fds.File {
		for _, svc := range f.Service {
			name := strings.TrimPrefix(f.GetPackage()+"."+svc.GetName(), ".")
			if c := a.CellByFullName[name]; c != nil && c.IsInput() && c.Behavior != nil {
				cells = append(cells, c)
				services = append(services, name)
			}
		}
	}
	return list(cells, func(c *archir.Cell) string {
		b := c.Behavior
		edges := list(b.Transitions, func(t *v2.TransitionSpec) string {
			return fmt.Sprintf("⟨%s,%s,%s⟩", literal(t.Source), literal(t.Event), literal(t.Target))
		})
		return fmt.Sprintf("⟨%s,%s,%s,%s,%s⟩", literal(c.FullName), list(b.States, literal),
			literal(b.Initial), list(b.Terminal, literal), edges)
	}), services
}
