package semantics

import (
	"cmp"
	"math"
	"slices"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

// Stage is the portable observation at a generated kernel boundary. Capacity
// always belongs to its *incoming* queue, including the first stage.
type Stage struct {
	Service     string `json:"service"`
	Input       string `json:"input"`
	Output      string `json:"output"`
	Parallelism uint32 `json:"parallelism"`
	Capacity    uint32 `json:"capacity"`
}

type Route struct {
	Entry  string  `json:"entry"`
	Stages []Stage `json:"stages"`
}

const pipeline = v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE

// Use zero-indegree walks over all source edges. This is deliberately
// different from collecting undirected components in the IR planner. A
// partial walk never licenses a suffix after a fork, cycle or remote leg.
func (s *Source) routes() {
	in, out := map[string][]*v2.ChannelSpec{}, map[string][]*v2.ChannelSpec{}
	for _, ch := range s.Links {
		a, b := ch.GetSrc().GetCell(), ch.GetDst().GetCell()
		in[b] = append(in[b], ch)
		out[a] = append(out[a], ch)
	}
	covered := map[string]bool{}
	for _, entry := range s.Cells {
		if entry.Language != s.Target || len(in[entry.Name]) != 0 || len(out[entry.Name]) != 1 || out[entry.Name][0].GetCombinator() != pipeline {
			continue
		}
		var stages []Stage
		for c := entry; c != nil && c.Language == entry.Language && c.Unit == entry.Unit && len(in[c.Name]) <= 1 && len(out[c.Name]) <= 1; {
			input, output := c.PipelinePorts()
			if input == nil || output == nil {
				break
			}
			q := input.Backpressure
			if len(in[c.Name]) == 1 {
				link := in[c.Name][0]
				if link.GetDst().GetPort() != input.PortName || stages[len(stages)-1].Output != input.MessageType || !inherits(input, link) {
					break
				}
				q = link.Backpressure
			}
			if q.GetKind() != v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK || q.Capacity == 0 || q.Capacity > math.MaxInt32 {
				break
			}
			c.PipelineInput = q
			stages = append(stages, Stage{c.Name, input.MessageType, output.MessageType, max(1, c.Cell.Concurrency.Parallelism), q.Capacity})
			if len(out[c.Name]) == 0 {
				if len(stages) >= 2 && inherits(output, nil) {
					s.Routes = append(s.Routes, Route{entry.Name, stages})
					for _, stage := range stages {
						covered[stage.Service] = true
					}
				}
				break
			}
			ch := out[c.Name][0]
			if ch.GetCombinator() != pipeline || ch.GetSrc().GetPort() != output.PortName || !inherits(output, ch) ||
				!async(ch) || ch.Transport != v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT || ch.PartitionKeyExpr != "" ||
				(ch.MessageType != "" && ch.MessageType != output.MessageType) {
				break
			}
			c = s.ByName[ch.GetDst().GetCell()]
		}
	}
	for _, ch := range s.Links[:s.Explicit] {
		if ch.GetCombinator() != pipeline {
			continue
		}
		for _, e := range []*v2.EndpointRef{ch.Src, ch.Dst} {
			c := s.ByName[e.GetCell()]
			if c != nil && c.Language == s.Target && !covered[c.Name] {
				s.Uncovered = append(s.Uncovered, ch.Id)
				break
			}
		}
	}
}

type communication interface {
	GetInteraction() v2.InteractionKind
	GetDelivery() v2.DeliveryGuarantee
	GetLocality() v2.LocalityMode
}

func async(ch communication) bool {
	return ch.GetInteraction() == v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE &&
		(ch.GetDelivery() == 0 || ch.GetDelivery() == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE) &&
		ch.GetLocality() != v2.LocalityMode_LOCALITY_MODE_ZERO_COPY_SHARED_MEM
}

func inherits(port *v2.PortDeclaration, ch *v2.ChannelSpec) bool {
	p, q := port.GetBackpressure(), ch.GetBackpressure()
	return p.GetKind() == 0 && p.GetCapacity() == 0 || p.GetKind() == q.GetKind() && p.GetCapacity() == q.GetCapacity()
}

// PipelinePorts returns the original input and output port options of
// an eligible local kernel, before inheriting a channel's queue discipline.
func (c *Service) PipelinePorts() (input, output *v2.PortDeclaration) {
	cell := c.Cell
	if c.legacyStore {
		return nil, nil
	}
	co, mode, durable, sup := cell.GetConcurrency(), cell.GetState().GetAccessMode(), cell.GetState().GetDurability(), cell.GetSupervision()
	if !c.LocalFile || !c.Internal || len(c.Descriptor.Method) != 0 || len(cell.GetPorts()) != 2 ||
		co.GetModel() != v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE ||
		co.GetShardCount() != 0 || co.GetPartitionKeyExpr() != "" || co.GetBatchSize() != 0 || co.GetWatermarkMs() != 0 || co.GetPinCpuCore() ||
		cell.GetCodegenBoundary().GetBoundary() == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM ||
		(mode != 0 && mode != v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS && mode != v2.StateAccessMode_STATE_ACCESS_MODE_SHARED_READ_VIEW) ||
		durable.GetWalEnabled() || durable.GetSnapshotEveryNEvents() != 0 || durable.GetStorageRef() != "" ||
		sup.GetStrategy() != 0 || sup.GetMaxRestarts() != 0 || sup.GetWindowSeconds() != 0 || sup.GetSupervisorCell() != "" ||
		sup.GetCircuitBreaker().GetFailureThreshold() != 0 || sup.GetCircuitBreaker().GetResetTimeoutMs() != 0 {
		return nil, nil
	}
	for _, p := range cell.Ports {
		if !async(p) || p.TimerIntervalMs != 0 {
			return nil, nil
		}
		switch p.Direction {
		case v2.PortDirection_PORT_DIRECTION_IN:
			input = p
		case v2.PortDirection_PORT_DIRECTION_OUT:
			output = p
		}
	}
	return
}

// TopologyRoutes includes the other language's explicit deployments.
// Implicit deployment languages have already been resolved in Read.
func (s *Source) TopologyRoutes() []Route {
	all := slices.Clone(s.Routes)
	for _, lang := range []v2.TargetLanguage{v2.TargetLanguage_TARGET_LANGUAGE_GO, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT} {
		if lang == s.Target {
			continue
		}
		other := &Source{Target: lang, Links: s.Links, ByName: map[string]*Service{}}
		for _, c := range s.Cells {
			copyOf := *c
			other.Cells = append(other.Cells, &copyOf)
			other.ByName[c.Name] = &copyOf
		}
		other.routes()
		all = append(all, other.Routes...)
	}
	slices.SortFunc(all, func(a, b Route) int { return cmp.Compare(a.Entry, b.Entry) })
	return all
}
