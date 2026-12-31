package backend

import (
	"maps"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

func TestCapabilitiesFollowTheLocalProjection(t *testing.T) {
	for _, target := range []string{Go, FullStack, TypeScript} {
		t.Run(target, func(t *testing.T) {
			p := Lookup(target)
			other := Lookup(TypeScript)
			if p.NodeServer() {
				other = Lookup(Go)
			}
			a := &archir.Architecture{CellByFullName: map[string]*archir.Cell{}}
			cell := func(name string) *archir.Cell {
				c := &archir.Cell{FullName: name, Deployment: archir.DeploymentSpec{Unit: "local", Language: p.Language}}
				a.Cells = append(a.Cells, c)
				a.CellByFullName[name] = c
				return c
			}
			actor := cell("actor")
			actor.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_SINGLE_WRITER
			actor.Supervision.MaxRestarts = 3
			actor.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_PURE_KERNEL_HOOK
			group := cell("group")
			group.Concurrency = actor.Concurrency
			group.Supervision.SupervisorCell = "actor"
			job := cell("job")
			job.Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_DURABLE_WORKFLOW
			job.State.WALEnabled = true
			job.Behavior = &v2.BehaviorSpec{States: []string{"done"}, Initial: "done", Terminal: []string{"done"}}
			job.CodegenBoundary = v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM
			cell("table").State.StorageRef = "db:orders"
			cell("replica").Concurrency.Model = v2.ConcurrencyModel_CONCURRENCY_MODEL_CRDT_CONCURRENT
			remote := cell("remote")
			remote.Deployment.Language = other.Language
			remote.Behavior = job.Behavior
			cell("absent").Deployment.Language = v2.TargetLanguage_TARGET_LANGUAGE_JAVA
			ring := archir.BackpressureSpec{Kind: v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_MPSC, Capacity: 8}
			actor.Ports = []archir.PortDecl{{Name: "in", Backpressure: ring}, {Name: "spare", Backpressure: ring}}
			a.Channels = []*archir.Channel{
				{ID: "queue", Src: archir.Endpoint{Cell: "external"}, Dst: archir.Endpoint{Cell: "actor", Port: "in"}, Backpressure: ring},
				{ID: "bridge", Src: archir.Endpoint{Cell: "actor"}, Dst: archir.Endpoint{Cell: "remote"}, Backpressure: ring},
			}
			want := map[string]Support{
				"actor/supervision": Generated, "actor/kernel-hook": ApplicationRequired,
				"group/supervision": ApplicationRequired, "replica/crdt": ApplicationRequired,
				"job/durable-workflow": ApplicationRequired, "job/durability": ApplicationRequired,
				"job/behavior": ModelOnly, "job/custom-worker": ApplicationRequired,
				"queue/ring-buffer": Generated, "bridge/ring-buffer": ApplicationRequired,
				"actor.spare/ring-buffer": ModelOnly, "absent/deployment": Unsupported,
			}
			if target == TypeScript {
				want["actor/supervision"], want["group/supervision"] = ModelOnly, ModelOnly
				want["queue/ring-buffer"], want["bridge/ring-buffer"], want["replica/crdt"] = Unsupported, Unsupported, Unsupported
			}
			got := map[string]Support{}
			for _, c := range p.Capabilities(a) {
				key := c.Subject + "/" + c.Feature
				if got[key] != "" || c.Detail == "" {
					t.Fatalf("duplicate or unexplained capability %+v", c)
				}
				got[key] = c.Support
			}
			if !maps.Equal(got, want) {
				t.Fatalf("want %v, got %v", want, got)
			}
		})
	}
}

func TestOperationProviders(t *testing.T) {
	cell := &archir.Cell{FullName: "fleet.Sensor", Deployment: archir.DeploymentSpec{Language: Lookup(Go).Language}}
	arch := &archir.Architecture{Cells: []*archir.Cell{cell}, CellByFullName: map[string]*archir.Cell{cell.FullName: cell}, Operations: []archir.Operation{
		{Service: cell.FullName, Method: "Get", Kind: "query", DeliveryGuard: "CheckReading"},
	}}
	check := func(target string, supported bool) {
		t.Helper()
		if err := Lookup(target).ValidateOperations(arch); (err == nil) != supported {
			t.Fatalf("%s supported=%t, got %v", target, supported, err)
		}
	}
	check(Go, true)
	check(FullStack, true)
	check(TypeScript, false)
	features := map[string]Support{}
	for _, cap := range Lookup(Go).Capabilities(arch) {
		if cap.Subject == "/fleet.Sensor/Get" {
			features[cap.Feature] = cap.Support
		}
	}
	if !maps.Equal(features, map[string]Support{"query": ModelOnly, "delivery_guard": Generated, "delivery_predicate": ApplicationRequired}) {
		t.Fatalf("features: %v", features)
	}
	cell.Deployment.Language = Lookup(TypeScript).Language
	check(TypeScript, false)
	check(FullStack, false)
	arch.Operations[0].DeliveryGuard = ""
	check(TypeScript, true)
	arch.Operations[0].View = "readings"
	check(TypeScript, false)
	cell.Deployment.Language = Lookup(Go).Language
	check(Go, false)
	check(FullStack, true)
	arch.Operations = append(arch.Operations, archir.Operation{Service: cell.FullName, Method: "Reset", Kind: "command", Invalidates: []string{"readings"}})
	check(FullStack, true)
	arch.Operations = arch.Operations[1:]
	check(Go, false)
}

func TestCommandFormsRequireLocalFullStackCommand(t *testing.T) {
	for _, target := range []string{Go, TypeScript, FullStack} {
		p := Lookup(target)
		local := &archir.Cell{FullName: "fleet.Sensor", Deployment: archir.DeploymentSpec{Language: p.Language}}
		remote := &archir.Cell{FullName: "fleet.Remote", Deployment: archir.DeploymentSpec{Language: v2.TargetLanguage_TARGET_LANGUAGE_JAVA}}
		arch := &archir.Architecture{
			Cells:          []*archir.Cell{local, remote},
			CellByFullName: map[string]*archir.Cell{local.FullName: local, remote.FullName: remote},
			Operations: []archir.Operation{
				{Service: local.FullName, Method: "Read", Kind: "query"},
				{Service: local.FullName, Method: "Reset", Kind: "command"},
				{Service: remote.FullName, Method: "Remove", Kind: "command"},
			},
		}
		forms := map[string]Support{}
		for _, c := range p.Capabilities(arch) {
			if c.Feature == "command-form" {
				forms[c.Subject] = c.Support
			}
		}
		want := map[string]Support{}
		if target == FullStack {
			want["/fleet.Sensor/Reset"] = Generated
		}
		if !maps.Equal(forms, want) {
			t.Fatalf("%s command forms: got %v, want %v", target, forms, want)
		}
	}
}
