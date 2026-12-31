package archir

import (
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// LocalSubscription selects a single in-process append-only consumer. A
// subscriber acknowledges admission only. A durable or routed channel needs
// its own delivery adapter. Synthetic dependency edges never imply a binding.
func (a *Architecture) LocalSubscription(c *Cell) *PortDecl {
	if c == nil || !c.IsInput() || !c.HasArchV2 || !c.Internal || len(c.ConsumesEvents) != 1 || !c.Supervision.OneForOne() ||
		c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM ||
		c.State.AccessMode != v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG ||
		c.State.StateMessage != "" || c.State.WALEnabled || c.State.StorageRef != "" || c.State.SnapshotEveryNEvents != 0 ||
		c.Concurrency.Model != v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER ||
		c.Concurrency.PartitionKeyExpr != "" || c.Concurrency.ShardCount != 0 ||
		c.Concurrency.Parallelism > 1 || c.Concurrency.PinCPUCore || c.Concurrency.BatchSize != 0 || c.Concurrency.WatermarkMS != 0 {
		return nil
	}
	var port *PortDecl
	for _, p := range c.Ports {
		if p.Direction != v2.PortDirection_PORT_DIRECTION_IN || p.Interaction == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC {
			continue
		}
		if port != nil || p.Interaction != v2.InteractionKind_INTERACTION_KIND_PUBSUB || p.RPC != "" ||
			p.MessageType != c.ConsumesEvents[0] || p.Delivery != v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE ||
			p.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM || p.TimerIntervalMS != 0 {
			return nil
		}
		port = &p
	}
	if port == nil {
		return nil
	}
	bound := false
	for _, ch := range a.Channels {
		if ch.Synthetic || ch.Dst.Cell != c.FullName || ch.Dst.Port != port.Name {
			continue
		}
		source := a.CellByFullName[ch.Src.Cell]
		if bound || source == nil || !source.IsInput() || !slices.Contains(source.EmitsEvents, port.MessageType) ||
			!a.IsLocalChannel(ch, v2.TargetLanguage_TARGET_LANGUAGE_GO) || ch.MessageType != port.MessageType ||
			ch.Transport != v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT || ch.Delivery != port.Delivery ||
			ch.Interaction != port.Interaction || ch.PartitionKeyExpr != "" ||
			ch.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM {
			return nil
		}
		if !ch.Backpressure.omitted() {
			if !port.Backpressure.omitted() && port.Backpressure != ch.Backpressure {
				return nil
			}
			port.Backpressure = ch.Backpressure
		}
		bound = true
	}
	if _, ok := port.Backpressure.Mailbox(); !bound || !ok {
		return nil
	}
	// The adapter can advance a control graph only when every reachable
	// state accepts the event without consulting an application guard.
	if b := c.Behavior; b != nil {
		count := map[string]int{}
		for _, edge := range b.Transitions {
			if edge.Event != port.MessageType {
				return nil
			}
			count[edge.Source]++
		}
		for _, state := range b.States {
			if count[state] != 1 {
				return nil
			}
		}
	}
	return port
}
