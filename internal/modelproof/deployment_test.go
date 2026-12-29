package modelproof

import (
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// A local edge still occupies a global ID. Both parallel edges must be
// accounted for, and external edges come last regardless of input order.
func TestDeploymentSlices(t *testing.T) {
	service := func(name, unit string, language v2.TargetLanguage) *archir.Cell {
		return &archir.Cell{FullName: name, Deployment: archir.DeploymentSpec{Unit: unit, Language: language}}
	}
	link := func(src, dst string) *archir.Channel {
		return &archir.Channel{Src: archir.Endpoint{Cell: src}, Dst: archir.Endpoint{Cell: dst}}
	}
	a := &archir.Architecture{
		Cells: []*archir.Cell{service("A", "worker", goLang), service("B", "ui", v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT),
			service("C", "worker", goLang)},
		Channels: []*archir.Channel{
			link("external", "B"), link("B", "A"), link("A", "C"), link("C", "external"), link("B", "A"),
		},
	}
	want := `[⟨"ui",4,[1],[0, 2],[3]⟩,
    ⟨"worker",1,[0, 2],[4],[0, 2]⟩]`
	if got := deploymentSlices(a); got != want {
		t.Fatalf("deployment partition lost channel identity:\n%s", got)
	}
}

// Modify only the proposed deployment data. Checking the original descriptor
// again would hide whether the composition checker catches these faults.
const deploymentDrift = `
namespace DeploymentDrift
open SfCore Application

def accepts (us : List Deployment.Slice) (g : Translation.Graph := descriptor) : Bool :=
  Deployment.check language g catalog methods us

example : accepts units = true := by decide +kernel
example : accepts units.tail = false := by decide +kernel
example : accepts (units ++ units) = false := by decide +kernel
-- A remote unit stays remote after this substitution, but its backend changed.
example : accepts (units.modify 0 fun u => {u with language := 3}) = false := by decide +kernel
example : accepts (units.modify 0 fun u => {u with nodes := [0, 1]}) = false := by decide +kernel
example : accepts (units.modify 0 fun u => {u with incoming := []}) = false := by decide +kernel
example : accepts (units.modify 1 fun u => {u with outgoing := [0, 0]}) = false := by decide +kernel

def replaceFirst (f : Translation.Link → Translation.Link) : Translation.Graph :=
  {descriptor with links := descriptor.links.modify 0 f}

-- TS client -> Go hub, checked even for a target that hosts only the hub.
example : accepts units (replaceFirst fun l => {l with transport := 1}) = false := by decide +kernel
example : accepts units (replaceFirst fun l => {l with transport := 0}) = false := by decide +kernel
example : accepts units (replaceFirst fun l => {l with payload := "other"}) = false := by decide +kernel
end DeploymentDrift
#audit_sfcore
`
