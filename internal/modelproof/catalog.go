package modelproof

import (
	"fmt"
	"maps"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// Record all IR sites before selection, including remote cells, services
// with no methods, and workers for which the application must supply wiring.
// Lean derives the expected registrations without using the plan or probes.
func catalog(a *archir.Architecture, lang v2.TargetLanguage) string {
	explicit := 0
	for _, ch := range a.Channels {
		if !ch.Synthetic && ch.Src.Cell != "external" && ch.Dst.Cell != "external" {
			explicit++
		}
	}
	sites := list(a.Cells, func(c *archir.Cell) string { return site(c, lang) })
	return fmt.Sprintf("⟨%s, %d⟩", sites, explicit)
}

func site(c *archir.Cell, lang v2.TargetLanguage) string {
	var ports []archir.PortDecl
	for _, p := range c.Ports {
		if p.RPC == "" {
			ports = append(ports, p)
		}
	}
	names := slices.Sorted(maps.Keys(c.RPCInputs))
	d, co, state := c.Deployment, c.Concurrency, c.State
	remote := d.Language
	if remote == lang {
		remote = 0 // The same local model can be built for both peers.
	}
	return fmt.Sprintf("⟨%s, %t, %t, %t, %s, %s, %s, %d, %d, %s, %s, %d, %d, %d, %d, %t, %t, %s, %t, %d, %t, %d⟩",
		literal(c.FullName), c.IsInput(), d.Language == lang, c.Internal, literal(d.Unit), list(names, literal), list(ports, irPort),
		co.Model, state.AccessMode, literal(state.StateMessage), literal(co.PartitionKeyExpr), co.ShardCount,
		co.Parallelism, co.BatchSize, co.WatermarkMS, co.PinCPUCore, c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM,
		literal(state.StorageRef), state.WALEnabled, state.SnapshotEveryNEvents, c.Supervision != (archir.SupervisionSpec{}), remote)
}

func irPort(p archir.PortDecl) string {
	kind := p.Backpressure.Kind
	// The graph abstraction treats absence as unbounded. The local
	// lowering distinguishes inheritance from an explicit UNBOUNDED.
	if p.Backpressure.Implicit() {
		kind = v2.BackpressureKind_BACKPRESSURE_KIND_UNSPECIFIED
	}
	return fmt.Sprintf("⟨%s, %s, %d, %d, %d, %d, %d, %d, %d⟩", literal(p.Name), literal(p.MessageType),
		p.Direction, p.Interaction, p.Delivery, p.Locality, p.TimerIntervalMS, kind, p.Backpressure.Capacity)
}
