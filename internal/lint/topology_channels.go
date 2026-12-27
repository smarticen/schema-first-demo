package lint

import (
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

func checkChannel(arch *archir.Architecture, ch *archir.Channel) []TopologyViolation {
	src, dst := arch.CellByFullName[ch.Src.Cell], arch.CellByFullName[ch.Dst.Cell]
	var out []TopologyViolation
	if ch.InProcess() && src != nil && dst != nil && !src.Deployment.SameProcess(dst.Deployment) {
		out = append(out, TopologyViolation{"CROSS_DEPLOYMENT_DEPENDENCY", ch.ID,
			fmt.Sprintf("%s (%s, %s) cannot call %s (%s, %s) in process, declare an explicit remote transport",
				src.FullName, src.Deployment.Unit, src.Deployment.Language, dst.FullName, dst.Deployment.Unit, dst.Deployment.Language)})
	}
	// A projected depends_on was already checked as a cell-level reference.
	if ch.Synthetic {
		return out
	}
	if _, ok := v2.InteractionKind_name[int32(ch.Interaction)]; !ok || ch.Interaction == v2.InteractionKind_INTERACTION_KIND_UNSPECIFIED {
		out = append(out, TopologyViolation{"INVALID_CHANNEL_INTERACTION", ch.ID,
			fmt.Sprintf("channel requires a known interaction, got %s", ch.Interaction)})
	}
	out = append(out, checkEnums(ch.ID, ch.Transport, ch.Combinator, ch.Delivery, ch.Locality, ch.Backpressure.Kind)...)
	if v := checkBackpressure(ch.ID, "channel", ch.Backpressure); v != nil {
		out = append(out, *v)
	}
	if ch.Transport == v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER && !ch.Backpressure.IsRingBuffer() {
		out = append(out, TopologyViolation{"INVALID_CHANNEL_TRANSPORT", ch.ID, "in-process ring transport requires SPSC or MPSC ring backpressure"})
	}
	if ch.MessageType != "" && !arch.AllMessages[ch.MessageType] {
		out = append(out, TopologyViolation{"UNKNOWN_CHANNEL_MESSAGE", ch.ID, fmt.Sprintf("channel message_type %q not declared", ch.MessageType)})
	}
	if ch.Src.Cell == "external" && ch.Dst.Cell == "external" {
		out = append(out, TopologyViolation{"INVALID_CHANNEL_ENDPOINT", ch.ID, "both endpoints cannot be external"})
	}
	if ch.Src.Cell == "external" && dst != nil && dst.Internal && isPublicIngress(ch) {
		out = append(out, TopologyViolation{"INTERNAL_CHANNEL_INGRESS", ch.ID, fmt.Sprintf("internal module %s cannot receive public RPC traffic", dst.FullName)})
	}

	source, sourceErr := checkEndpoint(ch, src, ch.Src, "src", v2.PortDirection_PORT_DIRECTION_OUT)
	target, targetErr := checkEndpoint(ch, dst, ch.Dst, "dst", v2.PortDirection_PORT_DIRECTION_IN)
	for _, issue := range []*TopologyViolation{sourceErr, targetErr} {
		if issue != nil {
			out = append(out, *issue)
		}
	}
	if ch.MessageType == "" && source.message != "" && target.message != "" && source.message != target.message {
		out = append(out, TopologyViolation{"PORT_MESSAGE_MISMATCH", ch.ID, fmt.Sprintf("source sends %s, destination expects %s", source.message, target.message)})
	}
	out = append(out, checkChannelPlacement(ch, src, dst, source.locality, target.locality)...)
	return out
}

func isPublicIngress(ch *archir.Channel) bool {
	switch ch.Transport {
	case v2.WireTransport_WIRE_TRANSPORT_HTTP_REST, v2.WireTransport_WIRE_TRANSPORT_GRPC, v2.WireTransport_WIRE_TRANSPORT_WEBSOCKET_SSE:
		return true
	}
	return ch.Interaction == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC
}

func checkChannelPlacement(ch *archir.Channel, src, dst *archir.Cell, from, to v2.LocalityMode) []TopologyViolation {
	var out []TopologyViolation
	// A channel cannot silently relax a co-location constraint on its ports.
	modes := []v2.LocalityMode{ch.Locality, from, to}
	shared := slices.Contains(modes, v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM)
	if shared {
		switch ch.Transport {
		case v2.WireTransport_WIRE_TRANSPORT_HTTP_REST, v2.WireTransport_WIRE_TRANSPORT_GRPC,
			v2.WireTransport_WIRE_TRANSPORT_WEBSOCKET_SSE, v2.WireTransport_WIRE_TRANSPORT_KAFKA_NATS:
			out = append(out, TopologyViolation{"INVALID_CHANNEL_TRANSPORT", ch.ID,
				fmt.Sprintf("zero-copy shared memory is incompatible with %s", ch.Transport)})
		}
	}
	if src == nil || dst == nil {
		return out
	}
	if src.Internal && !dst.Internal && ch.Interaction == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC {
		out = append(out, TopologyViolation{"INTERNAL_DEP_ON_PUBLIC", ch.ID, fmt.Sprintf("internal module %s cannot call public service %s", src.FullName, dst.FullName)})
	}
	if shared || slices.Contains(modes, v2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA) {
		sz, dz := src.Deployment.LocalityZone, dst.Deployment.LocalityZone
		if sz != "" && dz != "" && sz != dz {
			out = append(out, TopologyViolation{"LOCALITY_ZONE_MISMATCH", ch.ID,
				fmt.Sprintf("channel or port requires co-located endpoints, got src zone %q != dst zone %q", sz, dz)})
		}
	}
	return out
}

type endpointContract struct {
	message  string
	locality v2.LocalityMode
}

func checkEndpoint(ch *archir.Channel, c *archir.Cell, ep archir.Endpoint, side string, dir v2.PortDirection) (endpointContract, *TopologyViolation) {
	issue := func(code, message string) (endpointContract, *TopologyViolation) {
		return endpointContract{}, &TopologyViolation{code, ch.ID, side + " " + message}
	}
	if strings.TrimSpace(ep.Cell) == "" {
		return issue("MISSING_CHANNEL_ENDPOINT", "requires a cell name or explicit external boundary")
	}
	if ep.Cell == "external" {
		return endpointContract{}, nil
	}
	if c == nil {
		return issue("UNKNOWN_CHANNEL_ENDPOINT", fmt.Sprintf("cell %q not declared", ep.Cell))
	}
	if strings.TrimSpace(ep.Port) == "" {
		return issue("MISSING_CHANNEL_ENDPOINT", fmt.Sprintf("cell %s requires a port name", c.FullName))
	}
	name := ep.Port
	check := func(message string, locality v2.LocalityMode) (endpointContract, *TopologyViolation) {
		if message != "" && ch.MessageType != "" && message != ch.MessageType {
			return issue("PORT_MESSAGE_MISMATCH", fmt.Sprintf("%s.%s uses %q but the channel declares %q", c.FullName, name, message, ch.MessageType))
		}
		return endpointContract{message, locality}, nil
	}
	// A real synchronous callee must resolve an existing method or port.
	// Logical source labels such as audit_call are still valid on legacy cells.
	declared := dir == v2.PortDirection_PORT_DIRECTION_IN && ch.Interaction == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC && len(c.RPCInputs) != 0
	rpc := endpointContract{message: c.RPCInputs[name]}
	for _, p := range c.Ports {
		if p.RPC != "" {
			if p.Name == name || p.RPC == name {
				rpc = endpointContract{p.MessageType, p.Locality}
			}
			continue
		}
		matches := p.Direction == dir || p.Direction == v2.PortDirection_PORT_DIRECTION_BIDI
		declared = declared || matches
		if p.Name != name {
			continue
		}
		if !matches {
			return issue("INVALID_PORT_DIRECTION", fmt.Sprintf("%s.%s has direction %s, expected %s", c.FullName, name, p.Direction, dir))
		}
		if p.Interaction != 0 && ch.Interaction != 0 && p.Interaction != ch.Interaction {
			return issue("PORT_INTERACTION_MISMATCH", fmt.Sprintf("%s.%s uses %s but the channel declares %s", c.FullName, name, p.Interaction, ch.Interaction))
		}
		return check(p.MessageType, p.Locality)
	}
	if rpc.message != "" {
		if dir == v2.PortDirection_PORT_DIRECTION_IN {
			switch ch.Interaction {
			case v2.InteractionKind_INTERACTION_KIND_SYNC_RPC:
				return check(rpc.message, rpc.locality)
			case v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE, v2.InteractionKind_INTERACTION_KIND_BATCH, v2.InteractionKind_INTERACTION_KIND_SIGNAL:
				if !slices.Contains(c.ConsumesEvents, ch.MessageType) {
					return check(rpc.message, rpc.locality)
				}
			}
		}
		// RPC names can also identify adapters for streams and domain events.
		return endpointContract{}, nil
	}
	if declared {
		return issue("UNKNOWN_CHANNEL_PORT", fmt.Sprintf("unknown port %s.%s", c.FullName, name))
	}
	return endpointContract{}, nil
}
