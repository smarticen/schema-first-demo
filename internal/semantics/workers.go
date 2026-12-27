package semantics

import (
	"fmt"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Worker is a local mailbox binding observed at a generated constructor.
// A single writer has one shard. Capacity excludes the active handler.
type Worker struct {
	Service, Input, State, KeyField string
	Capacity, Parallelism, Shards   uint32
	Block                           bool
}

// ActorDecl retains the raw numbers, including a zero shard_count or omitted
// input queue. The Lean specification independently supplies the defaults.
type ActorDecl struct {
	Service, Input, State, KeyField string
	Sharded                         bool
	ShardCount, Capacity            uint32
	Pressure                        v2.BackpressureKind
}

// Operator describes a standalone stateless command handler. Its output
// is user-defined. Do not confuse a single input with a connected pipeline.
type Operator struct {
	Service     string
	Input       *v2.PortDeclaration
	Parallelism uint32
}

func (s *Source) localWorkers() []*Service {
	wired := map[string]bool{}
	for _, ch := range s.Links[:s.Explicit] {
		wired[ch.Src.GetCell()] = true
		wired[ch.Dst.GetCell()] = true
	}
	var local []*Service
	for _, c := range s.Cells {
		if !c.LocalFile || !c.Internal || c.Language != s.Target || wired[c.Name] || c.legacyStore || len(c.Descriptor.Method) > 0 {
			continue
		}
		opt := c.Cell
		co, d := opt.GetConcurrency(), opt.GetState().GetDurability()
		if len(opt.GetPorts()) != 1 || opt.GetCodegenBoundary().GetBoundary() == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM ||
			co.GetBatchSize() != 0 || co.GetWatermarkMs() != 0 || co.GetPinCpuCore() || d.GetWalEnabled() ||
			d.GetSnapshotEveryNEvents() != 0 || d.GetStorageRef() != "" || !workerInput(opt.Ports[0]) {
			continue
		}
		local = append(local, c)
	}
	return local
}

func (s *Source) Operators() []Operator {
	var result []Operator
	for _, c := range s.localWorkers() {
		co, port := c.Cell.GetConcurrency(), c.Cell.Ports[0]
		if co.GetModel() == v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE &&
			c.StateMode == v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS && co.PartitionKeyExpr == "" && co.ShardCount == 0 &&
			(port.Delivery != v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY || co.Parallelism <= 1) {
			result = append(result, Operator{c.Name, port, co.Parallelism})
		}
	}
	return result
}

func (s *Source) Actors() ([]ActorDecl, error) {
	var out []ActorDecl
	var reg *protoregistry.Files
	for _, c := range s.localWorkers() {
		co, state, port := c.Cell.GetConcurrency(), c.Cell.GetState(), c.Cell.Ports[0]
		if state.GetAccessMode() != v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE || state.GetStateMessage() == "" {
			continue
		}
		sharded := co.GetModel() == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED
		if !sharded && co.GetModel() != v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER {
			continue
		}
		q := port.GetBackpressure()
		a := ActorDecl{Service: c.Name, Input: port.MessageType, State: state.StateMessage, Sharded: sharded,
			Pressure: q.GetKind(), Capacity: q.GetCapacity(), ShardCount: co.ShardCount}
		if sharded {
			if reg == nil {
				files, err := protodesc.NewFiles(s.Descriptors)
				if err != nil {
					return nil, err
				}
				reg = files
			}
			msg, err := reg.FindDescriptorByName(protoreflect.FullName(a.Input))
			if err != nil {
				return nil, err
			}
			a.KeyField = strings.TrimPrefix(co.PartitionKeyExpr, "msg.")
			input, ok := msg.(protoreflect.MessageDescriptor)
			if !ok {
				return nil, fmt.Errorf("%s input %q is not a message", c.Name, a.Input)
			}
			f := input.Fields().ByName(protoreflect.Name(a.KeyField))
			if f == nil || f.IsList() || f.IsMap() || f.Kind() != protoreflect.StringKind {
				continue
			}
		}
		out = append(out, a)
	}
	return out, nil
}

func workerInput(p *v2.PortDeclaration) bool {
	if p.Direction != v2.PortDirection_PORT_DIRECTION_IN || p.TimerIntervalMs != 0 ||
		p.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM ||
		(p.Interaction != 0 && p.Interaction != v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE) {
		return false
	}
	q := p.GetBackpressure()
	switch q.GetKind() {
	case v2.BackpressureKind_BACKPRESSURE_KIND_UNSPECIFIED:
		if q.GetCapacity() != 0 {
			return false
		}
	case v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST:
		if q.GetCapacity() == 0 {
			return false
		}
	default:
		return false
	}
	return p.Delivery == 0 || p.Delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE ||
		p.Delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY && q.GetKind() != v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST
}

// SplitWorkers partitions observations without dropping any unrecognized
// rows. Each result is checked against its own declarations in Lean.
func SplitWorkers(actors []ActorDecl, operators []Operator, observed []Worker) (boxes, stages []Worker, err error) {
	for _, w := range observed {
		if w.State != "" {
			boxes = append(boxes, w)
		} else {
			stages = append(stages, w)
		}
	}
	if len(actors) != len(boxes) || len(operators) != len(stages) {
		return nil, nil, fmt.Errorf("expected %d typed mailboxes and %d standalone stages, found %d and %d", len(actors), len(operators), len(boxes), len(stages))
	}
	for i, a := range actors {
		if a.Service != boxes[i].Service {
			return nil, nil, fmt.Errorf("expected mailbox %s, found %s", a.Service, boxes[i].Service)
		}
	}
	for i, op := range operators {
		if op.Service != stages[i].Service {
			return nil, nil, fmt.Errorf("expected stage %s, found %s", op.Service, stages[i].Service)
		}
	}
	return boxes, stages, nil
}
