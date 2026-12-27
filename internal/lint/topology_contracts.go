package lint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Proto3 preserves unknown numeric enum values. Never silently interpret
// those values as permissive defaults for routing, delivery or state access.
func checkEnums(owner string, values ...protoreflect.Enum) []TopologyViolation {
	var out []TopologyViolation
	for _, value := range values {
		if value.Descriptor().Values().ByNumber(value.Number()) == nil {
			out = append(out, TopologyViolation{"UNKNOWN_ENUM_VALUE", owner,
				fmt.Sprintf("unknown %s value %d", value.Descriptor().Name(), value.Number())})
		}
	}
	return out
}

// IDs are identities rather than display labels. Never let a map silently
// replace one user-defined component, channel or port with another.
func checkTopologyIdentifiers(arch *archir.Architecture) []TopologyViolation {
	var out []TopologyViolation
	for _, comb := range arch.Combinators {
		out = append(out, checkEnums(arch.ID, comb)...)
	}
	for _, name := range slices.Sorted(maps.Keys(arch.Messages)) {
		tc := arch.Messages[name]
		out = append(out, checkEnums(name, tc.AlgebraKind, tc.CRDTJoin, tc.Layout)...)
	}
	cells, channels := map[string]string{}, map[string]string{}
	units := map[string]*archir.Cell{}
	for _, c := range arch.Cells {
		if prev, ok := cells[c.ID]; ok {
			out = append(out, TopologyViolation{"DUPLICATE_CELL_ID", c.FullName, fmt.Sprintf("cell_id %q already used by %s", c.ID, prev)})
		}
		cells[c.ID] = c.FullName
		if c.ID == "" || strings.TrimSpace(c.ID) != c.ID {
			out = append(out, TopologyViolation{"INVALID_CELL_ID", c.FullName, fmt.Sprintf("invalid cell_id %q", c.ID)})
		}
		d := c.Deployment
		if prev := units[d.Unit]; prev != nil && prev.Deployment.Language != d.Language {
			out = append(out, TopologyViolation{"CONFLICTING_DEPLOYMENT", c.FullName,
				fmt.Sprintf("unit %q uses %s for %s and %s for %s", d.Unit, prev.Deployment.Language, prev.FullName, d.Language, c.FullName)})
		} else {
			units[d.Unit] = c
		}
	}
	for _, ch := range arch.Channels {
		if ch.Synthetic {
			continue
		}
		path := ch.Src.Cell + " -> " + ch.Dst.Cell
		if ch.ID == "" || strings.TrimSpace(ch.ID) != ch.ID {
			out = append(out, TopologyViolation{"INVALID_CHANNEL_ID", path, fmt.Sprintf("invalid channel id %q", ch.ID)})
		} else if prev, exists := channels[ch.ID]; exists {
			out = append(out, TopologyViolation{"DUPLICATE_CHANNEL_ID", path, fmt.Sprintf("channel id %q already used by %s", ch.ID, prev)})
		}
		channels[ch.ID] = path
	}
	return out
}

func checkCellContract(arch *archir.Architecture, c *archir.Cell) []TopologyViolation {
	out := checkEnums(c.FullName, c.State.AccessMode, c.CodegenBoundary, c.Supervision.Strategy)
	invalid := func(reason string) {
		out = append(out, TopologyViolation{"INVALID_CELL_CONTRACT", c.FullName, reason})
	}
	if name := c.State.StateMessage; name != "" && !arch.AllMessages[name] {
		out = append(out, TopologyViolation{"UNKNOWN_STATE_MESSAGE", c.FullName, fmt.Sprintf("unknown state_message %q", name)})
	}
	spec := c.Concurrency
	sharded := spec.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED
	pipeline := spec.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE
	if _, ok := v2.ConcurrencyModel_name[int32(spec.Model)]; !ok {
		invalid(fmt.Sprintf("unknown concurrency model %d", spec.Model))
	}
	if (sharded || spec.ShardCount != 0) && strings.TrimSpace(spec.PartitionKeyExpr) == "" {
		invalid("partitioned work requires partition_key_expr")
	}
	if spec.ShardCount != 0 && !sharded && !pipeline {
		invalid("shard_count requires PARTITIONED_SHARDED or DATAFLOW_PIPELINE")
	}
	if spec.Parallelism != 0 && !pipeline {
		invalid("parallelism applies only to DATAFLOW_PIPELINE workers")
	}
	if spec.PinCPUCore && spec.Parallelism > 1 {
		invalid("pin_cpu_core requires a single pipeline worker")
	}
	if spec.Parallelism > math.MaxInt32 || spec.ShardCount > math.MaxInt32 {
		invalid("worker and shard counts must fit a signed 32-bit index")
	}
	d := c.Deployment
	if _, ok := v2.TargetLanguage_name[int32(d.Language)]; !ok || strings.TrimSpace(d.Unit) != d.Unit {
		invalid(fmt.Sprintf("invalid deployment %q with language %s", d.Unit, d.Language))
	}
	if d.MaxReplicas != 0 && d.MinReplicas > d.MaxReplicas {
		invalid("min_replicas must not exceed max_replicas")
	}
	if parent := arch.CellByFullName[c.Supervision.SupervisorCell]; parent != nil && !d.SameProcess(parent.Deployment) {
		invalid(fmt.Sprintf("supervisor %q must run in the same deployment unit and language", parent.FullName))
	}
	return out
}

func checkPorts(arch *archir.Architecture, c *archir.Cell) []TopologyViolation {
	var out []TopologyViolation
	seen := map[string]bool{}
	for _, p := range c.Ports {
		out = append(out, checkEnums(c.FullName+"."+p.Name, p.Interaction, p.Delivery, p.Backpressure.Kind, p.Locality)...)
		if p.Name == "" || strings.TrimSpace(p.Name) != p.Name {
			out = append(out, TopologyViolation{"INVALID_PORT", c.FullName, fmt.Sprintf("invalid port name %q", p.Name)})
		}
		if seen[p.Name] || (c.RPCInputs[p.Name] != "" && p.RPC != p.Name) {
			out = append(out, TopologyViolation{"DUPLICATE_PORT", c.FullName, fmt.Sprintf("port name %q already in use", p.Name)})
		}
		seen[p.Name] = true
		if v := checkBackpressure(c.FullName, "port "+p.Name, p.Backpressure); v != nil {
			out = append(out, *v)
		}
		if p.RPC != "" {
			continue
		}
		if !arch.AllMessages[p.MessageType] {
			out = append(out, TopologyViolation{"UNKNOWN_PORT_MESSAGE", c.FullName, fmt.Sprintf("port %q references unknown message %q", p.Name, p.MessageType)})
		}
		if _, ok := v2.PortDirection_name[int32(p.Direction)]; !ok || p.Direction == v2.PortDirection_PORT_DIRECTION_UNSPECIFIED {
			out = append(out, TopologyViolation{"INVALID_PORT_DIRECTION", c.FullName, fmt.Sprintf("port %q requires IN, OUT or BIDI", p.Name)})
		}
		tick := p.Interaction == v2.InteractionKind_INTERACTION_KIND_TIMER_TICK
		if tick != (p.TimerIntervalMS > 0) {
			out = append(out, TopologyViolation{"INVALID_PORT", c.FullName, fmt.Sprintf("port %q requires a positive timer_interval_ms exactly for TIMER_TICK", p.Name)})
		}
	}
	return out
}
