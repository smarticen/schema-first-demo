package cli

import (
	"encoding/json"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/plugin/sftopology"
)

func TestBehaviorDocs(t *testing.T) {
	// A single event may have multiple outcomes. The self-loop also exercises
	// names that must remain data when embedded in an MDX component.
	model := &v2.BehaviorSpec{
		States:   []string{"inspecting", "accepted", "rejected"},
		Initial:  "inspecting",
		Terminal: []string{"accepted", "rejected"},
		Transitions: []*v2.TransitionSpec{
			{Source: "inspecting", Event: "verdict", Target: "accepted"},
			{Source: "inspecting", Event: "verdict", Target: "rejected"},
			{Source: "inspecting", Event: "</script>", Target: "inspecting"},
		},
	}
	// Behavior is independent of the presence of RPC methods.
	svc := &richService{
		FullName: "inspection.v1.Gate", Name: "Gate", Slug: "gate",
		Cell: &archir.Cell{HasArchV2: true, Behavior: model},
	}
	plain := &richService{
		FullName: "inspection.v1.Scale", Name: "Scale", Slug: "scale",
		Cell: &archir.Cell{HasArchV2: true},
	}
	ref := &reference{
		Docs: &richDocs{Services: []*richService{svc, plain}},
		Graph: &sftopology.Graph{Nodes: []sftopology.Node{
			{ID: svc.FullName, Name: svc.Name, Kind: "service", Behavior: model},
			{ID: plain.FullName, Name: plain.Name, Kind: "service"},
		}},
	}
	site := docSite{Name: "Inspection", Reference: ref}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	page := ref.serviceMDX(svc, "services/gate")
	for _, want := range []string{"BehaviorExplorer.astro", "<BehaviorExplorer ", "model={" + string(raw) + "}"} {
		if !strings.Contains(page, want) {
			t.Errorf("service page missing %q", want)
		}
	}
	if strings.Contains(page, "</script>") {
		t.Error("unescaped event in MDX")
	}
	if strings.Contains(ref.serviceMDX(plain, "services/scale"), "BehaviorExplorer") {
		t.Error("unexpected explorer for a service without behavior")
	}
	topology := ref.architectureMDX("architecture/topology")
	if !strings.Contains(topology, "/services/gate/#behavior") || strings.Contains(topology, "/services/scale/#behavior") {
		t.Error("architecture must link to behavior only for services that declare it")
	}
	for name, md := range map[string]string{
		"service": serviceMarkdown(svc),
		"export":  renderExportMarkdown(site, false),
	} {
		text := strings.ReplaceAll(md, "`", "")
		for _, row := range []string{"| 源状态 | 事件 | 目标状态 |", "| inspecting | verdict | accepted |", "| inspecting | verdict | rejected |"} {
			if !strings.Contains(text, row) {
				t.Errorf("%s missing transition table row %q", name, row)
			}
		}
	}
	pub := site.publicCopyForTest()
	public := renderExportMarkdown(pub, true)
	for _, p := range pub.Reference.pagesForSite(pub) {
		public += p.Markdown + p.MDX
	}
	for _, term := range []string{"inspecting", "verdict", "#behavior", "BehaviorExplorer"} {
		if strings.Contains(public, term) {
			t.Errorf("public docs leaked %q", term)
		}
	}
}

func TestBehaviorDiagram(t *testing.T) {
	model := &v2.BehaviorSpec{
		States: []string{"start", "end"}, Initial: "start", Terminal: []string{"end"},
		Transitions: []*v2.TransitionSpec{
			{Source: "start", Event: "check.again", Target: "start"},
			{Source: "start", Event: "通过", Target: "end"},
			{Source: "start", Event: "defer", Target: "start"},
		},
	}
	diagram := behaviorDiagram(model)
	for _, part := range []string{`s0(["start · 初态"])`, `s1(["end · 终态"])`, `s0 -->|"check.again / defer"| s0`, `s0 -->|"通过"| s1`} {
		if !strings.Contains(diagram, part) {
			t.Errorf("missing %q in %s", part, diagram)
		}
	}
	if md := behaviorMarkdown(model); !strings.Contains(md, "| `start` | `check.again` | `start` |") ||
		!strings.Contains(md, "| `start` | `defer` | `start` |") {
		t.Fatal("parallel events must remain distinct in the transition table")
	}
	model.Transitions[0].Event = "check|`\nagain"
	if md := behaviorMarkdown(model); strings.Contains(md, "```mermaid") || !strings.Contains(md, "check\\|`\\nagain") {
		t.Errorf("expected a table with escaped labels, got %s", md)
	}
}
