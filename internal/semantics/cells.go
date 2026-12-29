package semantics

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	v1 "schema-first-demo/gen/go/sf/v1"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Preserve the distinction between an inherited queue and explicitly
// unbounded storage. Both have the same effective graph capacity.
func sameQueue(raw *v2.BackpressureSpec, actual archir.BackpressureSpec) bool {
	if raw == nil {
		return actual.Implicit() && actual.Kind == v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED && actual.Capacity == 0
	}
	return !actual.Implicit() && actual.Kind == raw.Kind && actual.Capacity == raw.Capacity
}

func (c *Service) checkCell(x *archir.Cell) error {
	old, _ := proto.GetExtension(c.Descriptor.GetOptions(), v1.E_Service).(*v1.ServiceOptions)
	opt := c.Cell
	if !proto.Equal(opt.GetBehavior(), x.Behavior) {
		return fmt.Errorf("%s: behavior contract changed", c.Name)
	}
	meta := map[string]string{}
	maps.Copy(meta, old.GetMeta())
	maps.Copy(meta, opt.GetMeta())
	if c.LocalFile != x.IsInput() || (opt != nil) != x.HasArchV2 || x.ShortName != c.Descriptor.GetName() ||
		opt.GetCellId() != "" && opt.GetCellId() != x.ID || !maps.Equal(meta, x.Meta) ||
		x.CodegenBoundary != opt.GetCodegenBoundary().GetBoundary() || x.KernelContract != opt.GetCodegenBoundary().GetKernelContract() {
		return fmt.Errorf("%s: identity, metadata or kernel contract changed", c.Name)
	}
	d := opt.GetDeployment()
	if c.Zone != x.Deployment.LocalityZone || c.Runtime != x.Deployment.RuntimeProfile ||
		d.GetDataAffinity() != x.Deployment.DataAffinity || d.GetScaling().GetMinReplicas() != x.Deployment.MinReplicas ||
		d.GetScaling().GetMaxReplicas() != x.Deployment.MaxReplicas {
		return fmt.Errorf("%s: placement constraints changed", c.Name)
	}
	state, co, sp := opt.GetState(), opt.GetConcurrency(), opt.GetSupervision()
	dur := state.GetDurability()
	if x.State.StateMessage != state.GetStateMessage() || x.State.AccessMode != c.StateMode || x.State.StorageRef != c.Storage ||
		x.State.ScopeField != cmp.Or(state.GetScopeField(), old.GetResource().GetScopeField()) ||
		x.State.VersionField != cmp.Or(state.GetVersionField(), old.GetResource().GetVersionField()) ||
		x.State.WALEnabled != dur.GetWalEnabled() || x.State.SnapshotEveryNEvents != dur.GetSnapshotEveryNEvents() {
		return fmt.Errorf("%s: state, owner or persistence changed", c.Name)
	}
	if x.Concurrency.Model != cmp.Or(co.GetModel(), v2.ConcurrencyModel_CONCURRENCY_MODEL_STATELESS_PARALLEL) ||
		x.Concurrency.PartitionKeyExpr != co.GetPartitionKeyExpr() || x.Concurrency.ShardCount != co.GetShardCount() ||
		x.Concurrency.Parallelism != co.GetParallelism() || x.Concurrency.BatchSize != co.GetBatchSize() ||
		x.Concurrency.WatermarkMS != co.GetWatermarkMs() || x.Concurrency.PinCPUCore != co.GetPinCpuCore() {
		return fmt.Errorf("%s: concurrency contract changed", c.Name)
	}
	if x.Supervision.Strategy != sp.GetStrategy() || x.Supervision.SupervisorCell != sp.GetSupervisorCell() ||
		x.Supervision.MaxRestarts != sp.GetMaxRestarts() || x.Supervision.WindowSeconds != sp.GetWindowSeconds() ||
		x.Supervision.FailureThreshold != sp.GetCircuitBreaker().GetFailureThreshold() ||
		x.Supervision.ResetTimeoutMS != sp.GetCircuitBreaker().GetResetTimeoutMs() {
		return fmt.Errorf("%s: supervision changed", c.Name)
	}
	return c.checkPorts(x)
}

func (c *Service) checkPorts(x *archir.Cell) error {
	pos := 0
	for _, raw := range c.Cell.GetPorts() {
		if pos >= len(x.Ports) {
			return fmt.Errorf("%s: missing port %s", c.Name, raw.PortName)
		}
		p := x.Ports[pos]
		if p.RPC != "" || p.Name != raw.PortName || p.Direction != raw.Direction || p.MessageType != raw.MessageType ||
			p.Interaction != raw.Interaction || p.Delivery != raw.Delivery || p.Locality != raw.Locality ||
			p.TimerIntervalMS != raw.TimerIntervalMs || !sameQueue(raw.Backpressure, p.Backpressure) {
			return fmt.Errorf("%s: invalid port %s", c.Name, raw.PortName)
		}
		pos++
	}
	for _, rpc := range c.Descriptor.Method {
		input := strings.TrimPrefix(rpc.GetInputType(), ".")
		if input == "" || x.RPCInputs[rpc.GetName()] != input {
			return fmt.Errorf("%s: invalid RPC input %s", c.Name, rpc.GetName())
		}
		raw, _ := proto.GetExtension(rpc.GetOptions(), v2.E_Port).(*v2.PortOptions)
		if raw == nil {
			continue
		}
		if pos >= len(x.Ports) {
			return fmt.Errorf("%s: missing RPC port %s", c.Name, rpc.GetName())
		}
		p := x.Ports[pos]
		if p.RPC != rpc.GetName() || p.Name != cmp.Or(raw.PortName, rpc.GetName()) || p.Direction != v2.PortDirection_PORT_DIRECTION_IN ||
			p.MessageType != input || p.Interaction != raw.Interaction || p.Delivery != raw.Delivery ||
			p.Locality != raw.Locality || p.TimerIntervalMS != 0 || !sameQueue(raw.Backpressure, p.Backpressure) {
			return fmt.Errorf("%s: invalid RPC port %s", c.Name, rpc.GetName())
		}
		pos++
	}
	if pos != len(x.Ports) || len(x.RPCInputs) != len(c.Descriptor.Method) {
		return fmt.Errorf("%s: unexpected ports", c.Name)
	}
	return nil
}

func (s *Source) checkMessages(a *archir.Architecture) error {
	n, contracts := 0, 0
	var visit func(string, []*descriptorpb.DescriptorProto) error
	visit = func(pkg string, msgs []*descriptorpb.DescriptorProto) error {
		for _, m := range msgs {
			if m.GetOptions().GetMapEntry() {
				continue
			}
			name := strings.TrimPrefix(pkg+"."+m.GetName(), ".")
			if !a.AllMessages[name] {
				return fmt.Errorf("missing message %s", name)
			}
			n++
			raw, _ := proto.GetExtension(m.GetOptions(), v2.E_TypeContract).(*v2.TypeContractOptions)
			if raw != nil {
				contracts++
				actual := a.Messages[name]
				if actual == nil || actual.FullName != name || actual.AlgebraKind != raw.AlgebraKind ||
					actual.CRDTJoin != raw.CrdtJoin || actual.Layout != raw.Layout || !slices.Equal(actual.Invariants, raw.Invariants) {
					return fmt.Errorf("type contract %s changed", name)
				}
			}
			if err := visit(name, m.NestedType); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range s.Descriptors.GetFile() {
		if err := visit(f.GetPackage(), f.MessageType); err != nil {
			return err
		}
	}
	if n != len(a.AllMessages) || contracts != len(a.Messages) {
		return fmt.Errorf("expected %d messages and %d contracts", n, contracts)
	}
	return nil
}
