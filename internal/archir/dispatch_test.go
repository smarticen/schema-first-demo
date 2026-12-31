package archir

import (
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
)

func dispatchFixture() (*Architecture, *Cell) {
	a := localPipelineFixture()
	entry := a.CellByFullName["start"]
	owner := &Cell{
		FullName: "Owner", Internal: true, HasArchV2: true,
		State:       StateSpec{AccessMode: v2.StateAccessMode_STATE_ACCESS_MODE_OWNED_EXCLUSIVE},
		Concurrency: ConcurrencySpec{Model: v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER},
		Deployment:  entry.Deployment, Ports: []PortDecl{entry.Ports[0]},
		Behavior: &v2.BehaviorSpec{
			Initial: "idle", States: []string{"idle", "running", "done"}, Terminal: []string{"done"},
			Transitions: []*v2.TransitionSpec{
				{Source: "idle", Event: "apply", Target: "running"},
				{Source: "running", Event: "apply", Target: "running"},
				{Source: "running", Event: "success", Target: "done"},
				{Source: "running", Event: "failure", Target: "idle"},
			},
		},
		PipelineDispatch: &v2.PipelineDispatchSpec{Pipeline: "start", Event: "apply", OnSuccess: "success", OnFailure: "failure", TimeoutMs: 500},
	}
	a.Cells = append(a.Cells, owner)
	a.CellByFullName[owner.FullName] = owner
	return a, owner
}

func TestPipelineDispatchRequiresAnExecutableBinding(t *testing.T) {
	a, _ := dispatchFixture()
	if err := a.validateDispatches(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Cell){
		"wrong entry":          func(c *Cell) { c.PipelineDispatch.Pipeline = "map" },
		"missing pipeline":     func(c *Cell) { c.PipelineDispatch.Pipeline = "unknown" },
		"remote":               func(c *Cell) { c.Deployment.Unit = "other" },
		"node":                 func(c *Cell) { c.Deployment.Language = v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT },
		"custom":               func(c *Cell) { c.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM },
		"public":               func(c *Cell) { c.Internal = false },
		"persisted":            func(c *Cell) { c.State.WALEnabled = true },
		"stateful payload":     func(c *Cell) { c.State.StateMessage = "Book" },
		"shards":               func(c *Cell) { c.Concurrency.ShardCount = 2 },
		"supervisor group":     func(c *Cell) { c.Supervision.SupervisorCell = "other" },
		"output":               func(c *Cell) { c.Ports[0].Direction = v2.PortDirection_PORT_DIRECTION_OUT },
		"message mismatch":     func(c *Cell) { c.Ports[0].MessageType = "Partial" },
		"unbounded":            func(c *Cell) { c.Ports[0].Backpressure = BackpressureSpec{} },
		"exactly once":         func(c *Cell) { c.Ports[0].Delivery = v2.DeliveryGuarantee_DELIVERY_GUARANTEE_EXACTLY_ONCE },
		"extra RPC":            func(c *Cell) { c.RPCInputs = map[string]string{"Query": "State"} },
		"missing trigger":      func(c *Cell) { c.PipelineDispatch.Event = "notDeclared" },
		"missing completion":   func(c *Cell) { c.PipelineDispatch.OnSuccess = "retry" },
		"missing failure":      func(c *Cell) { c.PipelineDispatch.OnFailure = "lost" },
		"completion recursion": func(c *Cell) { c.PipelineDispatch.OnFailure = "apply" },
		"no deadline":          func(c *Cell) { c.PipelineDispatch.TimeoutMs = 0 },
		"ambiguous trigger": func(c *Cell) {
			c.Behavior.Transitions = append(c.Behavior.Transitions, &v2.TransitionSpec{Source: "running", Event: "apply", Target: "idle"})
		},
		"ambiguous completion": func(c *Cell) {
			c.Behavior.Transitions = append(c.Behavior.Transitions, &v2.TransitionSpec{Source: "running", Event: "success", Target: "idle"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, c := dispatchFixture()
			change(c)
			if err := a.validateDispatches(); err == nil || !strings.Contains(err.Error(), "Owner: pipeline_dispatch:") {
				t.Fatalf("expected dispatch diagnostic, got %v", err)
			}
		})
	}
}
