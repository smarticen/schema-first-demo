package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
)

func TestContractGraph(t *testing.T) {
	node := func(name string, private bool, deps ...string) *contract {
		return &contract{Name: name, Key: strings.ToLower(name), Private: private, deps: deps}
	}
	for _, tc := range []struct {
		want  string
		nodes []*contract
	}{
		{"unknown dependency", []*contract{node("A", true, "B")}},
		{"business package collision", []*contract{node("A", true), node("a", false)}},
		{"duplicate dependency", []*contract{node("A", false, "B", "B"), node("B", true)}},
		{"A -> B -> A", []*contract{node("A", true, "B"), node("B", true, "A")}},
		{"cannot depend on public", []*contract{node("A", true, "B"), node("B", false)}},
	} {
		t.Run(tc.want, func(t *testing.T) {
			if _, err := orderContracts(tc.nodes); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// Existing service communication is independent of port construction.
	a, b := node("A", false, "B", "Y", "X"), node("B", false, "A")
	x, y := node("X", true), node("Y", true, "X")
	got, err := orderContracts([]*contract{b, y, x, a})
	if err != nil || len(got) != 4 || got[0] != x || got[1] != y || got[2] != a || len(a.Ports) != 2 || a.Ports[0].Ports[0] != x {
		t.Fatalf("order/dependencies: %v %v", got, err)
	}
}

func TestIncrementalPlan(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &ProjectConfig{GoModule: "example.org/shop"}
	cfg.Targets.Go.BizDir = "backend/internal/biz"
	cfg.Targets.Go.SFOut = "gen/go/sf"
	cfg.Templates.OverrideDir = ".sf/templates"
	msg := func(name string) *protogen.Message { return &protogen.Message{GoIdent: protogen.GoIdent{GoName: name}} }
	method := &protogen.Method{GoName: "Compute", Input: msg("Basket"), Output: msg("Total")}
	nodes := []*contract{{Key: "price", Service: "PriceService", Dir: "internal/modules/price/v1", Private: true, Methods: []*protogen.Method{method}}}
	plan := func() (edits, error) { return planBusiness(root, cfg, nodes) }
	const main = "backend/cmd/server/main.go"
	write(main, "package main; func main(){}")
	if _, err := plan(); err == nil || !strings.Contains(err.Error(), "registerAdditional") {
		t.Fatalf("missing hook: %v", err)
	}
	write(main, "package main; func main(){registerAdditional(srv,cache,limiter,idem,logger)}")
	if _, err := plan(); err == nil || !strings.Contains(err.Error(), "legacy server") {
		t.Fatalf("expected legacy registration rejection: %v", err)
	}
	write(main, "package main; func main(){registerAdditional(srv,rpc,cache,limiter,idem,logger,db)}")
	write(".sf/templates/snippets/callback.go.tmpl", `package {{.Key}}
// custom implementation
func (b *Biz) {{.Method.GoName}}() {}
`)
	p, err := plan()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.apply(); err != nil {
		t.Fatal(err)
	}
	const biz = "backend/internal/biz/price/"
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, biz+name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(read("compute.go"), "custom implementation") || !strings.Contains(read("ports.sf.go"), "Compute(context.Context, *pb.Basket) (*pb.Total, error)") {
		t.Fatal("descriptor signature or template override missing")
	}
	old := read("compute.go") + "// local customization\n"
	write(biz+"compute.go", old)
	method.Output = msg("NewTotal")
	p, err = plan()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.apply(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read("ports.sf.go"), "pb.NewTotal") || read("compute.go") != old {
		t.Fatal("contract evolution overwrote business code")
	}
	if p, err := plan(); err != nil || len(p) != 0 {
		t.Fatalf("repeat plan: %v %v", p, err)
	}
	write(biz+"ports.sf.go", read("ports.sf.go")+"// protected\n")
	if _, err := plan(); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("edited generated file: %v", err)
	}
}
