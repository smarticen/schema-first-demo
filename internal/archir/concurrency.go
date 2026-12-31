package archir

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// EffectiveShardCount is the shared local execution default. Keep the original
// value in the IR so tools can distinguish omission from an explicit count.
func (s ConcurrencySpec) EffectiveShardCount() uint32 {
	if s.ShardCount != 0 {
		return s.ShardCount
	}
	return 4
}

// MailboxSpec bounds queued commands per shard, excluding the running handler.
type MailboxSpec struct {
	Capacity   uint32
	DropNewest bool
}

// OneForOne reports whether the native local guardian can honor this policy.
func (s SupervisionSpec) OneForOne() bool {
	return (s.Strategy == 0 || s.Strategy == v2.SupervisionStrategy_SUPERVISION_STRATEGY_ONE_FOR_ONE) &&
		s.SupervisorCell == "" && s.FailureThreshold == 0 && s.ResetTimeoutMS == 0
}

// Mailbox projects a local worker's port. An omitted policy waits for space,
// whereas explicit UNBOUNDED, DROP_OLDEST and ring policies need custom wiring.
func (b BackpressureSpec) Mailbox() (MailboxSpec, bool) {
	if b.omitted() {
		return MailboxSpec{Capacity: 256}, true
	}
	switch b.Kind {
	case v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK:
		return MailboxSpec{Capacity: b.Capacity}, b.Capacity != 0
	case v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST:
		return MailboxSpec{Capacity: b.Capacity, DropNewest: true}, b.Capacity != 0
	default:
		return MailboxSpec{}, false
	}
}

// A partition expression can be application-defined. When it is a direct
// reference to a single command, a misspelling must not disable sharding.
func checkPartition(c *Cell, messages map[string]protoreflect.MessageDescriptor) error {
	key, ok := strings.CutPrefix(c.Concurrency.PartitionKeyExpr, "msg.")
	if !ok || !protoreflect.Name(key).IsValid() || c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return nil
	}
	var input string
	for _, p := range c.Ports {
		if p.RPC != "" || p.Direction != v2.PortDirection_PORT_DIRECTION_IN {
			continue
		}
		if input != "" && input != p.MessageType {
			return nil // Multiple command types require application routing.
		}
		input = p.MessageType
	}
	if msg := messages[input]; msg != nil && msg.Fields().ByName(protoreflect.Name(key)) == nil {
		return fmt.Errorf("%s: partition_key_expr %q references missing field %s.%s", c.FullName, c.Concurrency.PartitionKeyExpr, input, key)
	}
	return nil
}

// LocalWorker is the portable single-input subset. Both generators must
// decline an RPC, a routed kernel or a promise they cannot implement.
// The independent descriptor reader checks the result of this selection.
func (c *Cell) LocalWorker() (MailboxSpec, error) {
	var none MailboxSpec
	if c == nil || !c.Internal || !c.HasArchV2 || c.importedFrom != "" || len(c.RPCInputs) != 0 ||
		len(c.Ports) != 1 || c.Ports[0].RPC != "" {
		return none, fmt.Errorf("local execution requires one input on an internal cell without RPCs")
	}
	if c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return none, fmt.Errorf("FULL_CUSTOM requires an application-owned worker")
	}
	co, state, p := c.Concurrency, c.State, c.Ports[0]
	if co.BatchSize != 0 || co.WatermarkMS != 0 || co.PinCPUCore || state.WALEnabled || state.SnapshotEveryNEvents != 0 || state.StorageRef != "" {
		return none, fmt.Errorf("batch, watermark, core affinity and persistence require a custom worker")
	}
	if p.Direction != v2.PortDirection_PORT_DIRECTION_IN || p.TimerIntervalMS != 0 || p.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM ||
		(p.Interaction != 0 && p.Interaction != v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE) {
		return none, fmt.Errorf("expected an asynchronous input without shared memory or timers")
	}
	switch co.Model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE:
		if co.PartitionKeyExpr != "" || co.ShardCount != 0 || state.AccessMode != v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS {
			return none, fmt.Errorf("a standalone stage must be stateless and unpartitioned")
		}
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER, v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED:
		if state.AccessMode != v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE || state.StateMessage == "" {
			return none, fmt.Errorf("a typed actor requires owned exclusive state and a state_message")
		}
	default:
		return none, fmt.Errorf("%s requires an application worker", co.Model)
	}
	mb, ok := p.Backpressure.Mailbox()
	if !ok {
		return none, fmt.Errorf("unsupported backpressure %s", p.Backpressure.Kind)
	}
	switch p.Delivery {
	case v2.DeliveryGuarantee_DELIVERY_GUARANTEE_UNSPECIFIED, v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE:
	case v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY:
		if mb.DropNewest || co.Parallelism > 1 {
			return none, fmt.Errorf("FIFO_PER_KEY requires serial workers and bounded blocking")
		}
	default:
		return none, fmt.Errorf("unsupported delivery %s", p.Delivery)
	}
	return mb, nil
}

// LocalCommand selects a single, explicitly asynchronous internal RPC. Its
// queue belongs to the application-side adapter, not to any event transport.
func (c *Cell) LocalCommand() *PortDecl {
	if c == nil || !c.Internal || !c.HasArchV2 || !c.IsInput() || c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return nil
	}
	var input *PortDecl
	for i := range c.Ports {
		p := &c.Ports[i]
		if p.Direction != v2.PortDirection_PORT_DIRECTION_IN {
			continue
		}
		// An implicit input already owns the mailbox.
		if p.Interaction == 0 && p.RPC == "" {
			return nil
		}
		if p.Interaction != v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE {
			continue
		}
		if input != nil || p.RPC == "" || p.MessageType == "" || p.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM ||
			!asyncAtMostOnce(p.Interaction, p.Delivery) {
			return nil
		}
		if c.service != nil {
			m := c.service.Methods().ByName(protoreflect.Name(p.RPC))
			if m == nil || m.IsStreamingClient() || m.IsStreamingServer() {
				return nil
			}
		}
		if _, err := queueCapacity(p.Backpressure); err != nil {
			return nil
		}
		input = p
	}
	return input
}

// LocalPollInterval recognizes the tick-only variant of a standalone pipeline.
// The Go projection also checks for routing and an empty signal descriptor.
func (c *Cell) LocalPollInterval() uint32 {
	if c == nil || len(c.Ports) != 1 || c.Ports[0].Interaction != v2.InteractionKind_INTERACTION_KIND_TIMER_TICK ||
		c.Concurrency.Model != v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE || c.Supervision != (SupervisionSpec{}) {
		return 0
	}
	port := c.Ports[0]
	if port.TimerIntervalMS == 0 || !port.Backpressure.omitted() || port.Delivery != 0 {
		return 0
	}
	// A tick replaces admission, all other standalone restrictions still apply.
	check := *c
	check.Ports = []PortDecl{port}
	check.Ports[0].Interaction = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE
	check.Ports[0].TimerIntervalMS = 0
	if _, err := check.LocalWorker(); err != nil {
		return 0
	}
	return port.TimerIntervalMS
}

// LocalWriter selects a command whose caller awaits the append handler.
func (c *Cell) LocalWriter() *PortDecl {
	if c.Concurrency.Model != v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER ||
		c.State.AccessMode != v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG {
		return nil
	}
	return c.LocalCommand()
}

// LocalPoller requires an empty signal. Explicit routes are checked separately.
func (a *Architecture) LocalPoller(c *Cell) bool {
	if c.LocalPollInterval() == 0 {
		return false
	}
	m := a.Message(c.Ports[0].MessageType)
	return m != nil && m.Fields().Len() == 0
}

// ShardKey selects the command field used by the generated Go mailbox.
func (c *Cell) ShardKey(input protoreflect.MessageDescriptor) protoreflect.FieldDescriptor {
	if input == nil {
		return nil
	}
	name := strings.TrimPrefix(c.Concurrency.PartitionKeyExpr, "msg.")
	f := input.Fields().ByName(protoreflect.Name(name))
	if f == nil || f.Kind() != protoreflect.StringKind || f.IsList() || f.IsMap() {
		return nil
	}
	return f
}

// NativeActorProps is the subset whose queue policy a bare Proto.Actor PID
// can honor. DROP_NEWEST and cancellation require the typed admission adapter.
func (c *Cell) NativeActorProps() bool {
	if c == nil || c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return false
	}
	var inputs int
	for _, p := range c.Ports {
		if p.Direction != v2.PortDirection_PORT_DIRECTION_IN || p.Interaction != v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE && (p.Interaction != 0 || p.RPC != "") {
			continue
		}
		inputs++
		if mb, ok := p.Backpressure.Mailbox(); !ok || mb.DropNewest || inputs > 1 {
			return false
		}
		if p.RPC != "" && c.LocalCommand() == nil {
			return false
		}
	}
	return true
}
