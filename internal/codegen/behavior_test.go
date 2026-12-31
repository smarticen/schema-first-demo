package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

func TestBehaviorProjectionDoesNotRequireAWorker(t *testing.T) {
	spec := &v2.BehaviorSpec{
		Initial: "in queue", States: []string{"in queue", "in.queue", "完成"}, Terminal: []string{"完成"},
		Transitions: []*v2.TransitionSpec{
			{Source: "in queue", Event: "begin", Target: "in.queue"},
			{Source: "in.queue", Event: "check.again", Target: "in.queue"},
			{Source: "in.queue", Event: "check-again", Target: "完成"},
			{Source: "in.queue", Event: "check-again", Target: "in queue"},
		},
	}
	order := &ServiceModel{Resource: "Order", FullName: "cart.OrderService", Cell: &archir.Cell{Behavior: spec}}
	custom := &ServiceModel{Resource: "Custom", Cell: &archir.Cell{Behavior: spec, CodegenBoundary: v2.CodegenBoundary_CODEGEN_BOUNDARY_FULL_CUSTOM}}
	project := &ProjectModel{Services: []*ServiceModel{order, custom}}
	root := t.TempDir()
	generate := func() {
		t.Helper()
		if err := project.generateArchitecture(GoOutput{Root: root}, ""); err != nil {
			t.Fatal(err)
		}
	}
	generate()
	dir := filepath.Join(root, "internal", "biz")
	path := filepath.Join(dir, "arch_behavior_gen.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"github.com/qmuntal/stateless", "OrderStateInQueue_2", "OrderState完成", "OrderEventCheckAgain_2",
		"OrderStep(", "stateless.FiringImmediate", `PermitReentry("check.again")`,
		`Permit("check-again", "完成", behaviorChoice("完成"))`, `Permit("check-again", "in queue", behaviorChoice("in queue"))`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q in %s", want, src)
		}
	}
	if strings.Contains(src, "CustomStep") || strings.Contains(src, "protoactor-go") {
		t.Fatal("leaked full custom behavior or unused worker")
	}
	for _, name := range []string{"arch_runtime_gen.go", "arch_lifecycle_gen.go", "arch_contract_gen_test.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected worker %s (%v)", name, err)
		}
	}
	project.Services = append(project.Services, &ServiceModel{FullName: "other.OrderService", Resource: order.Resource, Cell: order.Cell})
	if _, err := project.GoBehaviors(); err == nil || !strings.Contains(err.Error(), "OrderStep") {
		t.Fatalf("missing name conflict: %v", err)
	}
	project.Services = project.Services[:2]
	order.Cell.Behavior = nil
	generate()
	for _, name := range []string{"arch_behavior_gen.go", "arch_behavior_gen_test.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("stale %s (%v)", name, err)
		}
	}
}
