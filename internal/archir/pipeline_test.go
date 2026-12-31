package archir

import (
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

const pipelineGo = v2.TargetLanguage_TARGET_LANGUAGE_GO

func localPipelineFixture() *Architecture {
	a := &Architecture{CellByFullName: map[string]*Cell{}}
	queue := BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK, Capacity: 2}
	add := func(name, input, output string) {
		cell := &Cell{
			FullName: name, Internal: true,
			Concurrency: ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_DATAFLOW_PIPELINE},
			Deployment:  DeploymentSpec{Language: pipelineGo, Unit: "worker"},
			State:       StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_SHARED_READ_VIEW},
			Ports: []PortDecl{
				{Name: "in", Direction: v2.PortDirection_PORT_DIRECTION_IN, MessageType: input, Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE},
				{Name: "out", Direction: v2.PortDirection_PORT_DIRECTION_OUT, MessageType: output, Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE},
			},
		}
		a.CellByFullName[name] = cell
		a.Cells = append(a.Cells, cell)
	}
	add("finish", "Partial", "Result")
	add("start", "BatchRef", "SliceRef")
	add("map", "SliceRef", "Partial")
	a.CellByFullName["start"].Ports[0].Backpressure = queue
	a.CellByFullName["map"].Concurrency.Parallelism = 4
	connect := func(src, dst string) {
		a.Channels = append(a.Channels, &Channel{
			ID: src + "-" + dst, Src: Endpoint{src, "out"}, Dst: Endpoint{dst, "in"},
			Combinator:  v2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE,
			Interaction: v2.InteractionKind_INTERACTION_KIND_ASYNC_MESSAGE,
			Transport:   v2.WireTransport_WIRE_TRANSPORT_IN_PROCESS_DIRECT, Backpressure: queue,
		})
	}
	connect("map", "finish")
	connect("start", "map")
	return a
}

func TestLocalPipelinesOrderAndTypes(t *testing.T) {
	a := localPipelineFixture()
	plans, warnings := a.LocalPipelines(pipelineGo)
	if len(warnings) != 0 || len(plans) != 1 || len(plans[0].Stages) != 3 {
		t.Fatalf("%v, %v", plans, warnings)
	}
	steps := plans[0].Stages
	if plans[0].Name != "start" || steps[0].Input.MessageType != "BatchRef" || steps[0].Parallelism != 1 || steps[1].Parallelism != 4 || steps[2].Output.MessageType != "Result" {
		t.Fatalf("incorrect order or projection: %+v", plans)
	}
	if plans, warnings := a.LocalPipelines(v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT); len(plans)+len(warnings) != 0 {
		t.Fatalf("unexpected remote projection: %v, %v", plans, warnings)
	}
}

func TestPipelineStageEffectIsNotADataBranch(t *testing.T) {
	a := localPipelineFixture()
	stage := a.CellByFullName["map"]
	provider := &Cell{FullName: "archive.Service"}
	a.CellByFullName[provider.FullName] = provider
	stage.Needs = &v2.EffectRequirements{Rpc: []string{"archive.Service.Get", "archive.Service.Head"}}
	stage.inferEffectDependencies()
	rpc := &Channel{Src: Endpoint{Cell: stage.FullName}, Dst: Endpoint{Cell: provider.FullName}, Synthetic: true, Interaction: v2.InteractionKind_INTERACTION_KIND_SYNC_RPC}
	a.Channels = append(a.Channels, rpc)
	if plans, warnings := a.LocalPipelines(pipelineGo); len(warnings) != 0 || len(plans) != 1 || len(plans[0].Stages) != 3 || len(stage.DependsOn) != 1 {
		t.Fatalf("lost pipeline or duplicate dependency: %v %v %v", plans, warnings, stage.DependsOn)
	}
	for _, tc := range []struct {
		synthetic   bool
		interaction v2.InteractionKind
	}{
		{false, v2.InteractionKind_INTERACTION_KIND_SYNC_RPC},
		{true, v2.InteractionKind_INTERACTION_KIND_PUBSUB},
	} {
		rpc.Synthetic, rpc.Interaction = tc.synthetic, tc.interaction
		if plans, warnings := a.LocalPipelines(pipelineGo); len(plans) != 0 || len(warnings) == 0 {
			t.Fatalf("dropped a separate route %v", rpc)
		}
	}
}

func TestLocalPipelineNeverExecutesPartialRoutes(t *testing.T) {
	for name, mutate := range map[string]func(*Architecture){
		"cross-process":     func(a *Architecture) { a.Cells[0].Deployment.Unit = "elsewhere" },
		"unbounded intake":  func(a *Architecture) { a.Cells[1].Ports[0].Backpressure = BackpressureSpec{} },
		"unsupported batch": func(a *Architecture) { a.Cells[2].Concurrency.BatchSize = 10 },
		"timer":             func(a *Architecture) { a.Cells[1].Ports[0].TimerIntervalMS = 10 },
		"RPC":               func(a *Architecture) { a.Cells[2].RPCInputs = map[string]string{"Run": "X"} },
		"owned state": func(a *Architecture) {
			a.Cells[2].State.AccessMode = v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE
		},
		"wrong type": func(a *Architecture) { a.Cells[0].Ports[0].MessageType = "Mismatch" },
		"external":   func(a *Architecture) { a.Channels[0].Dst.Cell = "external" },
		"durable":    func(a *Architecture) { a.Channels[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_EXACTLY_ONCE },
		"remote":     func(a *Architecture) { a.Channels[0].Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC },
		"feedback": func(a *Architecture) {
			a.Channels[0].Combinator = v2.CompositionCombinator_COMPOSITION_COMBINATOR_FEEDBACK
		},
		"fan-out": func(a *Architecture) {
			a.Channels = append(a.Channels, &Channel{Src: Endpoint{"start", "out"}, Dst: Endpoint{"finish", "in"}})
		},
		"cycle": func(a *Architecture) {
			a.Channels = append(a.Channels, &Channel{Src: Endpoint{"finish", "out"}, Dst: Endpoint{"start", "in"}})
		},
		"conflicting capacity": func(a *Architecture) {
			a.Cells[0].Ports[0].Backpressure = a.Channels[0].Backpressure
			a.Cells[0].Ports[0].Backpressure.Capacity++
		},
		"explicit unbounded port": func(a *Architecture) {
			a.Cells[0].Ports[0].Backpressure.Kind = v2.BackpressureKind_BACKPRESSURE_KIND_UNBOUNDED
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := localPipelineFixture()
			mutate(a)
			plans, warnings := a.LocalPipelines(pipelineGo)
			if len(plans) != 0 || len(warnings) == 0 {
				t.Fatalf("expected diagnostics only, got %v, %v", plans, warnings)
			}
		})
	}
}

func TestPipelineOnlyRemoteNeighborRequiresRouting(t *testing.T) {
	for _, local := range []string{"start", "finish"} {
		a := localPipelineFixture()
		for _, cell := range a.Cells {
			if cell.FullName != local {
				cell.Deployment.Language = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT
			}
		}
		for _, channel := range a.Channels {
			channel.Transport = v2.WireTransport_WIRE_TRANSPORT_GRPC
		}
		plans, warnings := a.LocalPipelines(pipelineGo)
		if len(plans) != 0 || len(warnings) != 1 {
			t.Errorf("isolated %s must warn about manual routing: %v %v", local, plans, warnings)
		}
	}
}
