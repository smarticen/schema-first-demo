package backend

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// Support describes the built-in projection of one feature, never the
// correctness of user code or the availability of a deployed service.
type Support string

const (
	Generated           Support = "generated"
	ApplicationRequired Support = "application-required"
	ModelOnly           Support = "model-only"
	Unsupported         Support = "unsupported"
)

type Capability struct {
	Subject string
	Feature string
	Support Support
	Detail  string
}

// Capabilities reports only the requested deployment's owned inputs. A
// foreign service is not a local handler. An explicitly declared language
// without a bundled backend remains valid architecture metadata.
func (p Plan) Capabilities(arch *archir.Architecture) []Capability {
	out := p.operationCapabilities(arch)
	local := func(c *archir.Cell) bool {
		return c != nil && c.IsInput() && c.Deployment.Language == p.Language
	}
	for _, c := range arch.Cells {
		if local(c) {
			out = append(out, p.cellCapabilities(c)...)
		} else if c.IsInput() && !knownLanguage(c.Deployment.Language) {
			out = append(out, Capability{c.FullName, "deployment", Unsupported, "no bundled server for " + c.Deployment.Language.String()})
		}
	}

	// Only a channel with a ring backpressure policy selects a Go
	// constructor. A transport hint or port declaration alone is insufficient.
	connected := make(map[archir.Endpoint]bool)
	for _, ch := range arch.Channels {
		if !ch.Backpressure.IsRingBuffer() && ch.Transport != v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_RING_BUFFER {
			continue
		}
		if !local(arch.CellByFullName[ch.Src.Cell]) && !local(arch.CellByFullName[ch.Dst.Cell]) {
			continue
		}
		connected[ch.Src], connected[ch.Dst] = true, true
		row := Capability{ch.ID, "ring-buffer", ApplicationRequired, "provide routing outside the generated local queue"}
		switch {
		case p.NodeServer():
			row.Support, row.Detail = Unsupported, "Node workers have no ring buffer transport"
		case ch.Backpressure.IsRingBuffer() && arch.IsLocalChannel(ch, p.Language):
			row.Support, row.Detail = Generated, "Go ring constructor only, supply the handler and lifecycle binding"
		}
		out = append(out, row)
	}
	for _, c := range arch.Cells {
		if !local(c) {
			continue
		}
		for _, port := range c.Ports {
			if port.Backpressure.IsRingBuffer() && !connected[archir.Endpoint{Cell: c.FullName, Port: port.Name}] {
				out = append(out, Capability{c.FullName + "." + port.Name, "ring-buffer", ModelOnly, "no ring channel binds this port"})
			}
		}
	}
	// Use the actual shared pipeline selector, which checks the entire
	// connected component and rejects remote legs and partial routes.
	paths, _ := arch.LocalPipelines(p.Language)
	for _, path := range paths {
		if local(arch.CellByFullName[path.Name]) {
			out = append(out, Capability{path.Name, "pipeline", Generated, "local routing plan, supply the stage kernels"})
		}
	}
	slices.SortFunc(out, func(a, b Capability) int {
		return cmp.Or(strings.Compare(a.Subject, b.Subject), strings.Compare(a.Feature, b.Feature))
	})
	return out
}

// ValidateOperations shares the provider selection used by lint. A declared
// guard or view is an execution obligation, even for a foreign deployment.
func (p Plan) ValidateOperations(arch *archir.Architecture) error {
	for _, c := range p.operationCapabilities(arch) {
		if c.Support == Unsupported {
			return fmt.Errorf("%s: %s unsupported: %s", c.Subject, c.Feature, c.Detail)
		}
	}
	return nil
}

func (p Plan) operationCapabilities(arch *archir.Architecture) []Capability {
	var out []Capability
	for _, op := range arch.InputOperations() {
		rpc := "/" + op.Service + "/" + op.Method
		cell := arch.CellByFullName[op.Service]
		if cell.Internal || cell.Deployment.Language != p.Language {
			out = append(out, Capability{rpc, "operation", Unsupported, "requires a public RPC on the selected server"})
			continue
		}
		out = append(out, Capability{rpc, op.Kind, ModelOnly, "application owns business semantics"})
		if op.DeliveryGuard != "" {
			if p.GoModule() {
				out = append(out,
					Capability{rpc, "delivery_guard", Generated, "Kratos access middleware after successful unary handler, before delivery"},
					Capability{rpc, "delivery_predicate", ApplicationRequired, "bind middleware and implement " + op.DeliveryGuard})
			} else {
				out = append(out, Capability{rpc, "delivery_guard", Unsupported, "requires a Go server with application middleware"})
			}
		}
		view := func(feature, detail string) {
			if !p.ConnectGo() {
				out = append(out, Capability{rpc, feature, Unsupported, "requires the fullstack Connect-Query provider"})
				return
			}
			out = append(out, Capability{rpc, feature, Generated, detail})
		}
		if op.View != "" {
			view("view", op.View)
		}
		if len(op.Invalidates) > 0 {
			view("invalidates", strings.Join(op.Invalidates, ", "))
		}
	}
	return out
}

func knownLanguage(language v2.TargetLanguage) bool {
	for _, p := range targets {
		if p.Language == language {
			return true
		}
	}
	return false
}

func (p Plan) cellCapabilities(c *archir.Cell) []Capability {
	var out []Capability
	add := func(feature string, support Support, detail string) {
		out = append(out, Capability{c.FullName, feature, support, detail})
	}
	if c.Behavior != nil {
		add("behavior", ModelOnly, "validated control graph, application owns guards, effects and execution")
	}
	if c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		add("custom-worker", ApplicationRequired, "implement the full worker and its routing")
	} else if c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_PURE_KERNEL_HOOK || c.KernelContract != "" {
		add("kernel-hook", ApplicationRequired, "supply the business kernel")
	}
	switch c.Concurrency.Model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_DURABLE_WORKFLOW:
		add("durable-workflow", ApplicationRequired, "provide checkpointing and replay")
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT:
		if p.GoModule() {
			add("crdt", ApplicationRequired, "Go supplies a replica shell, implement the join and replication")
		} else {
			add("crdt", Unsupported, "Node workers have no CRDT replica runtime")
		}
	}
	// A CRUD table's db: reference alone does not request WAL or replay.
	s := c.State
	if s.WALEnabled || s.SnapshotEveryNEvents != 0 || (s.StorageRef != "" && !strings.HasPrefix(s.StorageRef, "db:")) {
		add("durability", ApplicationRequired, "provide persistent worker state and recovery")
	}
	if sup := c.Supervision; sup != (archir.SupervisionSpec{}) {
		actor := c.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER ||
			c.Concurrency.Model == v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED
		switch {
		case p.NodeServer():
			add("supervision", ModelOnly, "Node does not implement restart policies")
		case !actor || c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM:
			add("supervision", ApplicationRequired, "implement supervision for this worker")
		case sup.Strategy > v2.SupervisionStrategy_SUPERVISION_STRATEGY_ONE_FOR_ONE ||
			sup.SupervisorCell != "" || sup.FailureThreshold != 0 || sup.ResetTimeoutMS != 0:
			add("supervision", ApplicationRequired, "wire group policies, parent links or circuit breakers beyond the suture budget")
		default:
			add("supervision", Generated, "suture actor constructor with failure threshold and decay")
		}
	}
	return out
}
