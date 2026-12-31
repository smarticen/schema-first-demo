package backend

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"

	"google.golang.org/protobuf/proto"
	pb "google.golang.org/protobuf/types/descriptorpb"
)

func capabilityDetails(t *testing.T, rows []Capability, subject, feature string, want Support, fragments ...string) {
	t.Helper()
	var found Capability
	for _, row := range rows {
		if row.Subject == subject && row.Feature == feature {
			if found.Support != "" {
				t.Fatalf("duplicate capability %+v", row)
			}
			found = row
		}
	}
	if found.Support != want {
		t.Fatalf("%s %s: want %q, got %+v in %+v", subject, feature, want, found, rows)
	}
	for _, fragment := range fragments {
		if !strings.Contains(found.Detail, fragment) {
			t.Errorf("%+v missing %q", found, fragment)
		}
	}
}

func TestEffectCapabilitiesFollowResolvedBindings(t *testing.T) {
	service := func(name string, cell *v2.CellOptions, rpc string, port *v2.PortOptions) *pb.ServiceDescriptorProto {
		s := &pb.ServiceDescriptorProto{Name: proto.String(name), Options: &pb.ServiceOptions{}}
		proto.SetExtension(s.Options, v2.E_Cell, cell)
		if rpc != "" {
			m := &pb.MethodDescriptorProto{Name: proto.String(rpc), InputType: proto.String(".ops.Signal"), OutputType: proto.String(".ops.Signal"), Options: &pb.MethodOptions{}}
			proto.SetExtension(m.Options, v2.E_Port, port)
			s.Method = []*pb.MethodDescriptorProto{m}
		}
		return s
	}
	journal := &v2.CellOptions{Internal: true, State: &v2.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_APPEND_ONLY_LOG}, Concurrency: &v2.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER}}
	needs := &v2.EffectRequirements{Rpc: []string{"ops.Log.Append", "ops.Remote.Check", "ops.Cache.Read"}, Embeddings: true}
	app := &pb.FileDescriptorProto{Name: proto.String("app.proto"), Package: proto.String("ops"), Syntax: proto.String("proto3"), Options: &pb.FileOptions{}, Dependency: []string{"remote.proto"},
		Service: []*pb.ServiceDescriptorProto{
			service("Host", &v2.CellOptions{Needs: needs}, "", nil),
			service("Cache", &v2.CellOptions{Internal: true}, "Read", &v2.PortOptions{Policy: &v2.PolicySpec{TimeoutMs: 110}}),
			service("Log", journal, "Append", &v2.PortOptions{Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE, Backpressure: &v2.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 3}}),
		}}
	remote := &pb.FileDescriptorProto{Name: proto.String("remote.proto"), Package: proto.String("ops"), Syntax: proto.String("proto3"),
		MessageType: []*pb.DescriptorProto{{Name: proto.String("Signal")}},
		Service:     []*pb.ServiceDescriptorProto{service("Remote", &v2.CellOptions{Needs: &v2.EffectRequirements{Embeddings: true}}, "Check", &v2.PortOptions{})}}
	ch := &v2.ChannelSpec{Id: "probe", Src: &v2.EndpointRef{Cell: "ops.Host", Port: "verify"}, Dst: &v2.EndpointRef{Cell: "ops.Remote", Port: "Check"}, Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC, Transport: v2.WireTransport_WIRE_TRANSPORT_GRPC}
	proto.SetExtension(app.Options, v2.E_FileArch, &v2.FileArchOptions{Manifest: &v2.ArchitectureManifest{Topology: &v2.TopologySpec{Channels: []*v2.ChannelSpec{ch}}}})
	a, err := archir.BuildForInputs(&pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{app, remote}}, 0, func(path string) bool { return path == "app.proto" })
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{Go, FullStack} {
		rows := Lookup(target).Capabilities(a)
		capabilityDetails(t, rows, "ops.Host", "effect-embeddings", Generated, "net/http")
		capabilityDetails(t, rows, "ops.Host", "embedding-binding", ApplicationRequired)
		capabilityDetails(t, rows, "ops.Host -> ops.Cache.Read", "effect-direct", Generated, "110 ms", "Protovalidate")
		capabilityDetails(t, rows, "ops.Host -> ops.Remote.Check", "effect-grpc", Generated, "probe")
		capabilityDetails(t, rows, "ops.Host -> ops.Log.Append", "effect-writer", Generated, "completion")
		capabilityDetails(t, rows, "ops.Log", "actor-writer", Generated, "at-most-once")
		capabilityDetails(t, rows, "ops.Remote", "effect-embeddings", "")
		for _, rpc := range needs.Rpc {
			capabilityDetails(t, rows, "ops.Host -> "+rpc, "effect-binding", ApplicationRequired)
		}
	}
	if rows := Lookup(TypeScript).Capabilities(a); len(rows) > 0 {
		t.Fatal(rows)
	}
}

func TestWorkerCapabilitiesFollowAdmissionAndRouting(t *testing.T) {
	f := &pb.FileDescriptorProto{Name: proto.String("job.proto"), Package: proto.String("job"), Syntax: proto.String("proto3"),
		MessageType: []*pb.DescriptorProto{{Name: proto.String("Tick")}, {Name: proto.String("Task"), Field: []*pb.FieldDescriptorProto{
			{Name: proto.String("key"), Number: proto.Int32(1), Type: pb.FieldDescriptorProto_TYPE_STRING.Enum()},
			{Name: proto.String("index"), Number: proto.Int32(2), Type: pb.FieldDescriptorProto_TYPE_INT32.Enum()},
		}}}}
	a, err := archir.Build(&pb.FileDescriptorSet{File: []*pb.FileDescriptorProto{f}})
	if err != nil {
		t.Fatal(err)
	}
	c := &archir.Cell{FullName: "job.Run", Internal: true, HasArchV2: true, Deployment: archir.DeploymentSpec{Language: Lookup(Go).Language},
		State:       archir.StateSpec{StateMessage: "job.Task", AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE},
		Concurrency: archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_PARTITIONED_SHARDED, PartitionKeyExpr: "msg.key"},
		Ports:       []archir.PortDecl{{Name: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: "job.Task", Delivery: v2.DeliveryGuarantee_DELIVERY_GUARANTEE_FIFO_PER_KEY}}}
	a.Cells = []*archir.Cell{c}
	a.CellByFullName[c.FullName] = c
	check := func(feature string, want Support, fragments ...string) {
		t.Helper()
		capabilityDetails(t, Lookup(FullStack).Capabilities(a), c.FullName, feature, want, fragments...)
	}
	check("actor-mailbox", Generated, "4 shards", "FIFO per key")
	c.Concurrency.PartitionKeyExpr = "msg.index"
	check("actor-mailbox", "")
	check("worker-binding", ApplicationRequired)
	c.Concurrency = archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER}
	c.Ports[0].Backpressure = archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_DROP_NEWEST, Capacity: 3}
	check("actor-mailbox", "")
	check("actor-props", "")
	c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_AT_MOST_ONCE
	check("actor-mailbox", Generated, "drop newest")
	c.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
	check("actor-mailbox", "")
	c.CodegenBoundary = 0
	c.Ports[0].Backpressure = archir.BackpressureSpec{}
	check("actor-props", Generated)
	a.Channels = []*archir.Channel{{Src: archir.Endpoint{Cell: "external"}, Dst: archir.Endpoint{Cell: c.FullName}}}
	check("actor-mailbox", "")
	a.Channels[0].Synthetic = true
	check("actor-mailbox", Generated)
	c.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE
	c.State = archir.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS}
	check("pipeline-stage", Generated, "go-streams")
	c.Ports[0].Delivery = 0
	c.Ports[0].Interaction = v2.InteractionKind_INTERACTION_KIND_TIMER_TICK
	c.Ports[0].TimerIntervalMS = 42
	check("pipeline-stage", "")
	check("pipeline-poller", "")
	c.Ports[0].MessageType = "job.Tick"
	check("pipeline-poller", Generated, "42 ms")
	c.Deployment.Language = Lookup(TypeScript).Language
	check("pipeline-poller", "")
}

func TestPipelineCapabilitiesRequireACompleteRoute(t *testing.T) {
	const async = v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE
	queue := archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 2}
	a := &archir.Architecture{CellByFullName: map[string]*archir.Cell{}}
	for _, name := range []string{"start", "finish", "controller"} {
		c := &archir.Cell{FullName: name, Internal: true, HasArchV2: true, Deployment: archir.DeploymentSpec{Language: Lookup(Go).Language},
			State:       archir.StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_STATELESS},
			Concurrency: archir.ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE},
			Ports: []archir.PortDecl{
				{Name: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: "Task", Interaction: async, Backpressure: queue},
				{Name: "out", Direction: v2.PortDirection_PORT_DIRECTION_OUT, MessageType: "Task", Interaction: async},
			}}
		a.Cells = append(a.Cells, c)
		a.CellByFullName[name] = c
	}
	owner := a.CellByFullName["controller"]
	owner.Ports = owner.Ports[:1]
	owner.State.AccessMode = v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE
	owner.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER
	owner.Behavior = &v2.BehaviorSpec{}
	owner.PipelineDispatch = &v2.PipelineDispatchSpec{Pipeline: "start", OnSuccess: "done", OnFailure: "failed", TimeoutMs: 100}
	link := &archir.Channel{Src: archir.Endpoint{Cell: "start", Port: "out"}, Dst: archir.Endpoint{Cell: "finish", Port: "in"}, Backpressure: queue,
		Combinator: v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE, Transport: v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT, Interaction: async}
	a.Channels = []*archir.Channel{link}
	rows := Lookup(Go).Capabilities(a)
	capabilityDetails(t, rows, "start", "pipeline", Generated, "go-streams")
	capabilityDetails(t, rows, "finish", "worker-binding", ApplicationRequired, "start")
	capabilityDetails(t, rows, "controller", "pipeline-dispatch", Generated, "done/failed", "100 ms")
	link.Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC
	rows = Lookup(Go).Capabilities(a)
	capabilityDetails(t, rows, "start", "pipeline", "")
	capabilityDetails(t, rows, "finish", "pipeline-stage", "")
	capabilityDetails(t, rows, "controller", "pipeline-dispatch", "")
}
