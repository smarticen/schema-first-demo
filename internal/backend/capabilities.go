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
	Subject string  `json:"subject"`
	Feature string  `json:"feature"`
	Support Support `json:"support"`
	Detail  string  `json:"detail"`
}

// Capabilities reports only the requested deployment's owned inputs. A
// foreign service is not a local handler. An explicitly declared language
// without a bundled backend remains valid architecture metadata.
func (p Plan) Capabilities(arch *archir.Architecture) []Capability {
	out := p.operationCapabilities(arch)
	local := func(c *archir.Cell) bool {
		return c != nil && c.IsInput() && c.Deployment.Language == p.Language
	}
	// Only a channel with a ring backpressure policy selects a Go
	// constructor. A transport hint or port declaration alone is insufficient.
	routed := make(map[string]bool)
	connected := make(map[archir.Endpoint]bool)
	for _, ch := range arch.Channels {
		if !ch.Synthetic {
			routed[ch.Src.Cell], routed[ch.Dst.Cell] = true, true
		}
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
			row.Support, row.Detail = Generated, "go-disruptor ring constructor only, supply the handler and lifecycle binding"
		}
		out = append(out, row)
	}
	// A stage is either part of a complete local path or requires its own
	// routing. Never report the suffix of a broken path as a standalone stage.
	stages := make(map[string]string)
	paths, _ := arch.LocalPipelines(p.Language)
	for _, path := range paths {
		if !local(arch.CellByFullName[path.Name]) {
			continue
		}
		detail := "local routing plan, supply the stage kernels"
		if p.GoModule() {
			detail = "go-streams local pipeline, bounded queues and at-most-once delivery"
			for _, stage := range path.Stages {
				stages[stage.Cell.FullName] = path.Name
			}
		}
		out = append(out, Capability{path.Name, "pipeline", Generated, detail})
	}
	for _, c := range arch.Cells {
		if !local(c) {
			if c.IsInput() && !knownLanguage(c.Deployment.Language) {
				out = append(out, Capability{c.FullName, "deployment", Unsupported, "no bundled server for " + c.Deployment.Language.String()})
			}
			continue
		}
		out = append(out, p.cellCapabilities(c)...)
		if p.GoModule() {
			out = append(out, effectCapabilities(c)...)
			out = append(out, workerCapabilities(arch, c, stages, routed[c.FullName])...)
		}
		for _, port := range c.Ports {
			if port.Backpressure.IsRingBuffer() && !connected[archir.Endpoint{Cell: c.FullName, Port: port.Name}] {
				out = append(out, Capability{c.FullName + "." + port.Name, "ring-buffer", ModelOnly, "no ring channel binds this port"})
			}
		}
	}
	SortCapabilities(out)
	return out
}

// SortCapabilities keeps generator-specific additions in the same stable
// subject and feature order as the architecture projection.
func SortCapabilities(out []Capability) {
	slices.SortFunc(out, func(a, b Capability) int {
		return cmp.Or(strings.Compare(a.Subject, b.Subject), strings.Compare(a.Feature, b.Feature))
	})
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
		if p.GoModule() && c.HasGoBehavior() {
			add("behavior", Generated, "stateless Step validates events and explicit branch choices, application owns effects and persistence")
		} else {
			add("behavior", ModelOnly, "validated control graph, application owns guards, effects and execution")
		}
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
		case !sup.OneForOne():
			add("supervision", ApplicationRequired, "wire group policies, parent links or circuit breakers beyond one-for-one restarts")
		default:
			add("supervision", Generated, "Proto.Actor one-for-one guardian with a restart limit and window")
		}
	}
	return out
}

// The effect adapter belongs to the consumer even when the selected method
// belongs to an imported service. Only resolved needs grant method access.
func effectCapabilities(c *archir.Cell) []Capability {
	var out []Capability
	if c.Needs.GetEmbeddings() {
		out = append(out,
			Capability{c.FullName, "effect-embeddings", Generated, "net/http embedding adapter, batching and vector validation"},
			Capability{c.FullName, "embedding-binding", ApplicationRequired, "supply an EmbeddingHandler or configure a trusted endpoint, model and deadlines"})
	}
	for _, name := range c.Needs.GetRpc() {
		b := c.Effects[name]
		if b.Method == nil {
			continue
		}
		subject := c.FullName + " -> " + name
		feature, detail, bind := "effect-direct", "direct unary call without RPC middleware", "bind the internal handler and enforce business permissions"
		switch {
		case b.GRPCChannel != "":
			feature, detail = "effect-grpc", "public gRPC client adapter on "+b.GRPCChannel
			bind = "bind an authenticated gRPC client and manage its connection and credentials"
		case b.Writer:
			feature, detail = "effect-writer", "Proto.Actor writer adapter, acknowledges completion without committing the transaction"
			bind = "bind the acknowledged writer and decide transaction outcome"
		}
		detail += ", at most one handler invocation with Protovalidate checks"
		if b.TimeoutMS != 0 {
			detail += fmt.Sprintf(", context timeout %d ms", b.TimeoutMS)
		}
		out = append(out, Capability{subject, feature, Generated, detail}, Capability{subject, "effect-binding", ApplicationRequired, bind})
	}
	return out
}

// Match projectActors precedence. A generic supervisor or raw PID is not a
// schema-bound mailbox and an acknowledged command is not an event route.
func workerCapabilities(a *archir.Architecture, c *archir.Cell, stages map[string]string, routed bool) []Capability {
	if !c.Internal || !c.HasArchV2 || c.CodegenBoundary == v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM {
		return nil
	}
	var out []Capability
	add := func(feature string, support Support, detail string) {
		out = append(out, Capability{c.FullName, feature, support, detail})
	}
	model := c.Concurrency.Model
	switch model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER:
		if c.NativeActorProps() {
			add("actor-props", Generated, "native Proto.Actor producer with bounded blocking admission")
		}
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE:
	default:
		return nil
	}
	subscription, writer := a.LocalSubscription(c), c.LocalWriter()
	binding := "provide worker routing, handler and lifecycle"
	switch {
	case c.PipelineDispatch != nil:
		d := c.PipelineDispatch
		if entry, ok := stages[d.Pipeline]; ok && entry == d.Pipeline && c.HasGoBehavior() && model == v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER {
			add("pipeline-dispatch", Generated, fmt.Sprintf("Proto.Actor dispatch to %s, completion events %s/%s, timeout %d ms", d.Pipeline, d.OnSuccess, d.OnFailure, d.TimeoutMs))
			binding = "spawn the coordinator and stop it before shutting down the pipeline"
		}
	case stages[c.FullName] != "":
		binding = "supply the stage kernel for " + stages[c.FullName]
	case subscription != nil:
		add("event-subscription", Generated, "Proto.Actor at-most-once subscriber for "+subscription.MessageType+", acknowledges admission only")
		binding = "register the handler, choose when to publish and handle admission errors"
	case writer != nil:
		add("actor-writer", Generated, "Proto.Actor at-most-once local command "+writer.RPC+", acknowledges handler completion only")
		binding = "register the writer and decide whether to commit or roll back"
	case !routed && a.LocalPoller(c):
		add("pipeline-poller", Generated, fmt.Sprintf("go-streams poller every %d ms", c.LocalPollInterval()))
		binding = "bind load, apply, result and error handlers and manage shutdown"
	case !routed:
		if feature, detail := standaloneWorker(a, c); feature != "" {
			add(feature, Generated, detail)
			binding = "supply the handler and manage worker shutdown"
		}
	}
	add("worker-binding", ApplicationRequired, binding)
	return out
}

func standaloneWorker(a *archir.Architecture, c *archir.Cell) (feature, detail string) {
	mb, err := c.LocalWorker()
	if err != nil {
		return "", ""
	}
	port := c.Ports[0]
	delivery := "at-most-once"
	if port.Delivery == v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY {
		delivery = "FIFO per key"
	}
	admission := "block"
	if mb.DropNewest {
		admission = "drop newest"
	}
	detail = fmt.Sprintf("%s, %s, queue %d (%s)", port.MessageType, delivery, mb.Capacity, admission)
	switch c.Concurrency.Model {
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE:
		return "pipeline-stage", "go-streams standalone stage for " + detail
	case v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED:
		key := c.ShardKey(a.Message(port.MessageType))
		if key == nil {
			return "", ""
		}
		return "actor-mailbox", fmt.Sprintf("Proto.Actor %d shards by %s for %s", c.Concurrency.EffectiveShardCount(), key.Name(), detail)
	default:
		return "actor-mailbox", "Proto.Actor single writer for " + detail
	}
}
