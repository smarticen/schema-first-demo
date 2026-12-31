package archir

import (
	"fmt"
	"math"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// PipelinePlan is an executable local path, named after its entry service.
// Pipeline composition and placement are independent: the payload type can
// describe a small value, or a lease on an application-owned resident buffer.
type PipelinePlan struct {
	Name   string
	Stages []PipelineStep
}

// Capacity bounds the input queue. The entry port owns the first queue,
// subsequent steps use the capacity of their respective incoming channel.
type PipelineStep struct {
	Cell                  *Cell
	Input, Output         *PortDecl
	Capacity, Parallelism uint32
}

type stageEdges struct {
	in, out []*Channel
}

// LocalPipelines selects whole components only. A fork, cycle, remote leg or
// unsupported delivery contract cannot silently turn into a shorter pipeline.
func (a *Architecture) LocalPipelines(lang v2.TargetLanguage) ([]PipelinePlan, []string) {
	graph := make(map[string]*stageEdges)
	for _, c := range a.Cells {
		if c.Deployment.Language == lang && c.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE {
			graph[c.FullName] = new(stageEdges)
		}
	}
	var roots []string
	for _, ch := range a.Channels {
		// A stage's method dependency is invoked inside its kernel. Only
		// ignore this inferred RPC, never an explicit branch or event.
		if ch.Synthetic && a.IsSyncEdge(ch) && a.CellByFullName[ch.Src.Cell].EffectOnly(ch.Dst.Cell) {
			continue
		}
		src, dst := graph[ch.Src.Cell], graph[ch.Dst.Cell]
		if src != nil {
			src.out = append(src.out, ch)
		}
		if dst != nil {
			dst.in = append(dst.in, ch)
		}
		if ch.Combinator == v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE {
			// A local operator with only a remote neighbor is still a
			// declared pipeline. Diagnose it even without a local link.
			if src != nil {
				roots = append(roots, ch.Src.Cell)
			} else if dst != nil {
				roots = append(roots, ch.Dst.Cell)
			}
		}
	}
	slices.Sort(roots)
	var plans []PipelinePlan
	var warnings []string
	seen := make(map[string]bool)
	for _, name := range roots {
		if seen[name] {
			continue
		}
		// Inspect both directions, independently of descriptor declaration order.
		seen[name] = true
		component := []string{name}
		for i := 0; i < len(component); i++ {
			visit := func(adj string) {
				if graph[adj] != nil && !seen[adj] {
					seen[adj] = true
					component = append(component, adj)
				}
			}
			edges := graph[component[i]]
			for _, edge := range edges.in {
				visit(edge.Src.Cell)
			}
			for _, edge := range edges.out {
				visit(edge.Dst.Cell)
			}
		}
		plan, err := a.localPath(component, graph)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("[WARN] pipeline %s needs application routing: %v", name, err))
		} else {
			plans = append(plans, plan)
		}
	}
	slices.SortFunc(plans, func(x, y PipelinePlan) int { return strings.Compare(x.Name, y.Name) })
	slices.Sort(warnings)
	return plans, warnings
}

func (a *Architecture) localPath(component []string, graph map[string]*stageEdges) (PipelinePlan, error) {
	var plan PipelinePlan
	for _, name := range component {
		edges := graph[name]
		if len(edges.in) > 1 || len(edges.out) > 1 {
			return plan, fmt.Errorf("%s has fan-in or fan-out", name)
		}
		if len(edges.in) == 0 {
			plan.Name = name
		}
		if len(edges.out) > 0 && graph[edges.out[0].Dst.Cell] == nil {
			return plan, fmt.Errorf("channel %s leaves the local pipeline", edges.out[0].ID)
		}
	}
	if plan.Name == "" {
		return plan, fmt.Errorf("a cycle or external input has no unique entry")
	}
	for name := plan.Name; name != ""; {
		stage, err := localStep(a.CellByFullName[name])
		if err != nil {
			return plan, fmt.Errorf("%s: %w", name, err)
		}
		edges := graph[name]
		if len(plan.Stages) == 0 {
			stage.Capacity, err = queueCapacity(stage.Input.Backpressure)
		} else {
			prev := &plan.Stages[len(plan.Stages)-1]
			stage.Capacity, err = pipelineLink(prev, &stage, edges.in[0])
		}
		if err != nil {
			return plan, fmt.Errorf("%s: %w", name, err)
		}
		plan.Stages = append(plan.Stages, stage)
		if len(edges.out) == 0 {
			break
		}
		name = edges.out[0].Dst.Cell
	}
	if len(plan.Stages) != len(component) || len(plan.Stages) < 2 {
		return plan, fmt.Errorf("expected a single linear path")
	}
	end := plan.Stages[len(plan.Stages)-1].Output
	if !end.Backpressure.omitted() {
		return plan, fmt.Errorf("the final result is returned directly and cannot own a queue")
	}
	return plan, nil
}

func localStep(cell *Cell) (PipelineStep, error) {
	spec := cell.Concurrency
	stage := PipelineStep{Cell: cell, Parallelism: max(spec.Parallelism, 1)}
	if cell.importedFrom != "" {
		return stage, fmt.Errorf("import-only kernel, include %s in application inputs", cell.importedFrom)
	}
	if !cell.Internal || len(cell.RPCInputs) > 0 || cell.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return stage, fmt.Errorf("expected an internal kernel without RPCs")
	}
	switch cell.State.AccessMode {
	case v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS, v2.StateAccessMode_STATE_ACCESS_MODE_SHARED_READ_VIEW:
	default:
		return stage, fmt.Errorf("expected a stateless kernel or shared read view")
	}
	if spec.ShardCount != 0 || spec.PartitionKeyExpr != "" || spec.BatchSize != 0 || spec.WatermarkMS != 0 || spec.PinCPUCore ||
		cell.State.WALEnabled || cell.State.SnapshotEveryNEvents != 0 || cell.State.StorageRef != "" || cell.Supervision != (SupervisionSpec{}) ||
		spec.Parallelism > math.MaxInt32 {
		return stage, fmt.Errorf("partitioning, automatic batching, affinity, supervision and persistence require a custom worker")
	}
	for i := range cell.Ports {
		p := &cell.Ports[i]
		if !asyncAtMostOnce(p.Interaction, p.Delivery) || p.RPC != "" || p.TimerIntervalMS != 0 || p.MessageType == "" || p.Name == "" ||
			p.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM {
			return stage, fmt.Errorf("port %q needs an asynchronous in-process message", p.Name)
		}
		switch p.Direction {
		case v2.PortDirection_PORT_DIRECTION_IN:
			stage.Input = p
		case v2.PortDirection_PORT_DIRECTION_OUT:
			stage.Output = p
		}
	}
	if len(cell.Ports) != 2 || stage.Input == nil || stage.Output == nil {
		return stage, fmt.Errorf("expected one input and one output")
	}
	return stage, nil
}

func asyncAtMostOnce(kind v2.InteractionKind, delivery v2.DeliveryGuarantee) bool {
	return kind == v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE &&
		(delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_UNSPECIFIED || delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE)
}

func queueCapacity(bp BackpressureSpec) (uint32, error) {
	if bp.Kind != v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK || bp.Capacity == 0 || bp.Capacity > math.MaxInt32 {
		return 0, fmt.Errorf("expected BOUNDED_BLOCK with a positive capacity")
	}
	return bp.Capacity, nil
}

func (b BackpressureSpec) omitted() bool {
	return b.Defaulted || b == (BackpressureSpec{})
}

func pipelineLink(prev, next *PipelineStep, ch *Channel) (uint32, error) {
	if !prev.Cell.Deployment.SameProcess(next.Cell.Deployment) || ch.Synthetic ||
		ch.Combinator != v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE ||
		ch.Transport != v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT || ch.PartitionKeyExpr != "" ||
		ch.Locality == v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM || !asyncAtMostOnce(ch.Interaction, ch.Delivery) {
		return 0, fmt.Errorf("channel %s requires a direct, asynchronous, at-most-once PIPELINE in one process", ch.ID)
	}
	if ch.Src.Port != prev.Output.Name || ch.Dst.Port != next.Input.Name ||
		prev.Output.MessageType != next.Input.MessageType || (ch.MessageType != "" && ch.MessageType != next.Input.MessageType) {
		return 0, fmt.Errorf("channel %s has mismatched ports or messages", ch.ID)
	}
	for _, p := range []*PortDecl{prev.Output, next.Input} {
		if !p.Backpressure.omitted() && p.Backpressure != ch.Backpressure {
			return 0, fmt.Errorf("channel %s and port %s specify different queue policies", ch.ID, p.Name)
		}
	}
	return queueCapacity(ch.Backpressure)
}
