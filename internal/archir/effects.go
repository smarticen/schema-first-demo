package archir

import (
	"fmt"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Add providers to the service graph for cycle and deployment checks, but
// remember which edges grant only selected methods.
func (c *Cell) inferEffectDependencies() {
	for _, rpc := range c.Needs.GetRpc() {
		name := protoreflect.FullName(rpc)
		if !name.IsValid() || name.Parent() == "" {
			continue // validateEffects reports malformed names with the consumer.
		}
		provider := string(name.Parent())
		if !slices.Contains(c.DependsOn, provider) {
			c.DependsOn = append(c.DependsOn, provider)
			c.effectOnly = append(c.effectOnly, provider)
		}
	}
}

// EffectOnly reports whether a dependency requests individual methods
// without also requesting the entire provider through depends_on.
func (c *Cell) EffectOnly(provider string) bool {
	return slices.Contains(c.effectOnly, provider)
}

// EffectWriter identifies the same acknowledged command as the Go writer
// projection. A general async event cannot return a synchronous result.
func (c *Cell) EffectWriter(method string) bool {
	cmd := c.LocalCommand()
	return cmd != nil && cmd.RPC == method && c.Supervision.OneForOne() &&
		c.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER &&
		c.State.AccessMode == v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG
}

// RPCBinding keeps the original method so projections never infer a request
// from a message name or mistake an imported service for a local usecase.
type RPCBinding struct {
	Method      protoreflect.MethodDescriptor `json:"-"`
	GRPCChannel string                        `json:",omitempty"`
	Writer      bool                          `json:",omitempty"`
	TimeoutMS   uint32                        `json:",omitempty"`
}

// Explicit selection must never bypass a public RPC's ingress policy.
func (arch *Architecture) validateEffects() error {
	for _, c := range arch.Cells {
		if c.Needs == nil || !c.IsInput() {
			continue
		}
		if c.Deployment.Language != v2.TargetLanguage_TARGET_LANGUAGE_GO {
			return fmt.Errorf("%s: needs requires a Go consumer", c.FullName)
		}
		if !c.Needs.Embeddings && len(c.Needs.Rpc) == 0 {
			return fmt.Errorf("%s: needs has no capabilities", c.FullName)
		}
		slices.Sort(c.Needs.Rpc)
		c.Effects = make(map[string]RPCBinding, len(c.Needs.Rpc))
		for i, rpc := range c.Needs.Rpc {
			name := protoreflect.FullName(rpc)
			target := arch.CellByFullName[string(name.Parent())]
			if i > 0 && c.Needs.Rpc[i-1] == rpc {
				return fmt.Errorf("%s: duplicate needs.rpc %q", c.FullName, rpc)
			}
			if !name.IsValid() || target == nil || target == c {
				return fmt.Errorf("%s: needs.rpc %q requires a distinct service", c.FullName, rpc)
			}
			m := target.Descriptor().Methods().ByName(name.Name())
			if m == nil || m.IsStreamingClient() || m.IsStreamingServer() {
				return fmt.Errorf("%s: needs.rpc %q must name a unary method", c.FullName, rpc)
			}
			port, _ := sfopts.GetPortOptions(m)
			policy := port.GetPolicy()
			binding := RPCBinding{Method: m, TimeoutMS: policy.GetTimeoutMs()}
			if !target.IsInput() {
				ch, err := arch.importedEffect(c, target, m)
				if err != nil {
					return fmt.Errorf("%s: needs.rpc %q: %w", c.FullName, rpc, err)
				}
				binding.GRPCChannel = ch.ID
				c.Effects[rpc] = binding
				continue
			}
			if !target.Internal || !c.Deployment.SameProcess(target.Deployment) {
				return fmt.Errorf("%s: needs.rpc %q requires an internal service in the same Go deployment", c.FullName, rpc)
			}
			// The local handler never enters RPC middleware.
			if policy.GetAuth() != nil || policy.GetRateLimit() != nil || policy.GetCache() != nil ||
				policy.GetIdempotent() || policy.GetAuditLog() || policy.GetTransaction() != "" ||
				len(port.GetEmitsEvents()) != 0 || policy.GetRetry() != nil ||
				policy.GetCompensationMethod() != "" {
				return fmt.Errorf("%s: needs.rpc %q only supports timeout_ms, not RPC middleware, events or workflow policies", c.FullName, rpc)
			}
			binding.Writer = target.EffectWriter(string(m.Name()))
			if mode := port.GetInteraction(); mode != 0 && mode != v2.InteractionKind_INTERACTION_KIND_SYNC_RPC && !binding.Writer {
				return fmt.Errorf("%s: needs.rpc %q requires a synchronous RPC or acknowledged local writer", c.FullName, rpc)
			}
			// A direct call has no queue, deduplication or shared-memory transport.
			// An acknowledged writer already enforces its own mailbox contract.
			if !binding.Writer && !directEffect(port.GetDelivery(), convertBackpressure(port.GetBackpressure()), port.GetLocality()) {
				return fmt.Errorf("%s: needs.rpc %q direct calls require at most once delivery, no backpressure and no shared memory", c.FullName, rpc)
			}
			for _, ch := range arch.Channels {
				if ch.Src.Cell != c.FullName || ch.Dst.Cell != target.FullName || !arch.IsSyncEdge(ch) {
					continue
				}
				if ch.Synthetic {
					// The historical depends_on default promises retries. A
					// generated handler invokes its implementation only once.
					ch.Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE
					ch.Backpressure = convertBackpressure(port.GetBackpressure())
					continue
				}
				if !arch.IsLocalChannel(ch, v2.TargetLanguage_TARGET_LANGUAGE_GO) ||
					ch.Transport == v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER ||
					!directEffect(ch.Delivery, ch.Backpressure, ch.Locality) {
					return fmt.Errorf("%s: needs.rpc %q conflicts with channel %q, require a direct synchronous call", c.FullName, rpc, ch.ID)
				}
			}
			c.Effects[rpc] = binding
		}
	}
	return nil
}

// directRPC reports whether one synchronous invocation satisfies the port's
// delivery contract without a queue, retries or shared memory.
func directRPC(port *v2.PortOptions) bool {
	return (port.GetInteraction() == 0 || port.GetInteraction() == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC) &&
		directEffect(port.GetDelivery(), convertBackpressure(port.GetBackpressure()), port.GetLocality())
}

func directEffect(delivery v2.DeliveryGuarantee, queue BackpressureSpec, locality v2.LocalityMode) bool {
	return (delivery == 0 || delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE) &&
		queue.omitted() && locality != v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM
}

// Only an explicit channel to this specific imported method selects a client.
// Neither a service dependency nor a matching input message grants access.
func (arch *Architecture) importedEffect(from, to *Cell, method protoreflect.MethodDescriptor) (*Channel, error) {
	port, _ := sfopts.GetPortOptions(method)
	if mode := port.GetInteraction(); from.Internal || to.Internal || (mode != 0 && mode != v2.InteractionKind_INTERACTION_KIND_SYNC_RPC) {
		return nil, fmt.Errorf("imported provider must expose a public synchronous RPC")
	}
	name := port.GetPortName()
	if name == "" {
		name = string(method.Name())
	}
	var match *Channel
	for _, ch := range arch.Channels {
		if ch.Src.Cell != from.FullName || ch.Dst.Cell != to.FullName || ch.Dst.Port != name || !arch.IsSyncEdge(ch) {
			continue
		}
		if ch.ID == "" || ch.Src.Port == "" || ch.Synthetic || ch.Transport != v2.WireTransport_WIRE_TRANSPORT_GRPC || match != nil ||
			ch.Delivery != v2.DeliveryGuarantee_DELIVERY_GUARANTEE_UNSPECIFIED || !ch.Backpressure.omitted() ||
			ch.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM ||
			(ch.MessageType != "" && ch.MessageType != string(method.Input().FullName())) {
			return nil, fmt.Errorf("expected one typed gRPC channel to port %q, check channel %q", name, ch.ID)
		}
		match = ch
	}
	if match == nil {
		return nil, fmt.Errorf("missing explicit gRPC channel to port %q", name)
	}
	return match, nil
}
