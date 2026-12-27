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
