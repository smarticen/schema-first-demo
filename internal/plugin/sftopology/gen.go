// Package sftopology is the built-in multicall protoc plugin (`sf _plugin topology`)
// that emits architecture topology artifacts directly from Protobuf sf.v1 options:
//   - topology.mmd  (Mermaid flowchart LR)
//   - topology.json (machine-readable graph + topological order)
//   - topology.c4   (LikeC4 architecture model + view)
package sftopology

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"schema-first-demo/internal/sfopts"

	"google.golang.org/protobuf/compiler/protogen"
)

// Graph is the JSON schema emitted to topology.json.
type Graph struct {
	Nodes            []Node   `json:"nodes"`
	Edges            []Edge   `json:"edges"`
	TopologicalOrder []string `json:"topological_order"`
	Events           []string `json:"events"`
}

type Node struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"` // "service" | "module" | "db" | "cache" | "mq" | "ext" | "event"
	DeploymentUnit string `json:"deployment_unit,omitempty"`
	Domain         string `json:"domain,omitempty"`
	Owner          string `json:"owner,omitempty"`
	Summary        string `json:"summary,omitempty"`
}

type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"` // "depends_on" | "emits" | "consumes"
	Label string `json:"label,omitempty"`
}

type svcInfo struct {
	fullName       string
	shortName      string
	internal       bool
	unit           string
	domain         string
	owner          string
	summary        string
	dependsOn      []string
	emitsEvents    []string
	consumesEvents []string
}

// Run executes the plugin over stdin/stdout via protogen.
func Run() error {
	var runErr error
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		runErr = Generate(gen)
		return runErr
	})
	return runErr
}

// Generate writes topology.mmd, topology.json, and topology.c4 via protogen.
func Generate(gen *protogen.Plugin) error {
	svcMap := map[string]*svcInfo{}
	storeNodes := map[string]Node{}
	eventSet := map[string]bool{}

	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		path := f.Desc.Path()
		if strings.HasPrefix(path, "google/") || strings.HasPrefix(path, "buf/") || strings.HasPrefix(path, "sf/") {
			continue
		}
		for _, svc := range f.Services {
			full := string(svc.Desc.FullName())
			si := &svcInfo{
				fullName:  full,
				shortName: string(svc.Desc.Name()),
				unit:      "monolith",
			}
			if so, ok := sfopts.GetServiceOptions(svc.Desc); ok {
				si.internal = so.Internal
				si.domain = so.Domain
				si.owner = so.Owner
				si.summary = so.Summary
				if so.DeploymentUnit != "" {
					si.unit = so.DeploymentUnit
				}
				si.dependsOn = append([]string(nil), so.DependsOn...)
				si.consumesEvents = append([]string(nil), so.ConsumesEvents...)
			}
			emitted := map[string]bool{}
			for _, m := range svc.Methods {
				if mo, ok := sfopts.GetMethodOptions(m.Desc); ok {
					for _, ev := range mo.EmitsEvents {
						if !emitted[ev] {
							emitted[ev] = true
							si.emitsEvents = append(si.emitsEvents, ev)
						}
					}
				}
			}
			sort.Strings(si.dependsOn)
			sort.Strings(si.emitsEvents)
			sort.Strings(si.consumesEvents)
			svcMap[full] = si
		}
	}

	if len(svcMap) == 0 {
		return nil
	}

	var svcNames []string
	for n := range svcMap {
		svcNames = append(svcNames, n)
	}
	sort.Strings(svcNames)

	graph := Graph{
		Nodes:            []Node{},
		Edges:            []Edge{},
		TopologicalOrder: topoSort(svcNames, svcMap),
		Events:           []string{},
	}

	units := map[string][]*svcInfo{}
	for _, n := range svcNames {
		si := svcMap[n]
		kind := "service"
		if si.internal {
			kind = "module"
		}
		graph.Nodes = append(graph.Nodes, Node{
			ID:             si.fullName,
			Name:           si.shortName,
			Kind:           kind,
			DeploymentUnit: si.unit,
			Domain:         si.domain,
			Owner:          si.owner,
			Summary:        si.summary,
		})
		units[si.unit] = append(units[si.unit], si)

		for _, dep := range si.dependsOn {
			label := "depends on"
			if target, ok := svcMap[dep]; ok {
				if target.internal {
					label = "in-process"
				} else {
					label = "RPC"
				}
			} else if k, ok := storeKind(dep); ok {
				storeNodes[dep] = Node{ID: dep, Name: dep, Kind: k}
				label = k
			}
			graph.Edges = append(graph.Edges, Edge{
				From:  si.fullName,
				To:    dep,
				Kind:  "depends_on",
				Label: label,
			})
		}
		for _, ev := range si.emitsEvents {
			eventSet[ev] = true
			graph.Edges = append(graph.Edges, Edge{
				From:  si.fullName,
				To:    ev,
				Kind:  "emits",
				Label: "emits",
			})
		}
		for _, ev := range si.consumesEvents {
			eventSet[ev] = true
			graph.Edges = append(graph.Edges, Edge{
				From:  ev,
				To:    si.fullName,
				Kind:  "consumes",
				Label: "consumes",
			})
		}
	}

	var storeIDs []string
	for id := range storeNodes {
		storeIDs = append(storeIDs, id)
	}
	sort.Strings(storeIDs)
	for _, id := range storeIDs {
		graph.Nodes = append(graph.Nodes, storeNodes[id])
	}

	for ev := range eventSet {
		graph.Events = append(graph.Events, ev)
	}
	sort.Strings(graph.Events)
	for _, ev := range graph.Events {
		graph.Nodes = append(graph.Nodes, Node{
			ID:   ev,
			Name: shortName(ev),
			Kind: "event",
		})
	}

	// 1. topology.json
	jsonBytes, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return err
	}
	gj := gen.NewGeneratedFile("topology.json", "")
	gj.P(string(jsonBytes))

	// 2. topology.mmd
	gm := gen.NewGeneratedFile("topology.mmd", "")
	gm.P("flowchart LR")
	var unitNames []string
	for u := range units {
		unitNames = append(unitNames, u)
	}
	sort.Strings(unitNames)
	for _, u := range unitNames {
		gm.P(fmt.Sprintf("  subgraph %s[%q]", safeID("unit_"+u), u))
		for _, si := range units[u] {
			if si.internal {
				gm.P(fmt.Sprintf("    %s[%q]", safeID(si.fullName), si.shortName+" (internal)"))
			} else {
				gm.P(fmt.Sprintf("    %s([%q])", safeID(si.fullName), si.shortName))
			}
		}
		gm.P("  end")
	}
	for _, id := range storeIDs {
		gm.P(fmt.Sprintf("  %s[(%q)]", safeID(id), id))
	}
	for _, ev := range graph.Events {
		gm.P(fmt.Sprintf("  %s((%q))", safeID(ev), shortName(ev)))
	}
	for _, e := range graph.Edges {
		switch e.Kind {
		case "emits":
			gm.P(fmt.Sprintf("  %s -. emits .-> %s", safeID(e.From), safeID(e.To)))
		case "consumes":
			gm.P(fmt.Sprintf("  %s -. consumes .-> %s", safeID(e.From), safeID(e.To)))
		default:
			gm.P(fmt.Sprintf("  %s -->|%s| %s", safeID(e.From), e.Label, safeID(e.To)))
		}
	}

	// 3. topology.c4 (LikeC4)
	gc := gen.NewGeneratedFile("topology.c4", "")
	gc.P("// Code generated by `sf _plugin topology`. DO NOT EDIT.")
	gc.P("specification {")
	gc.P("  element service { style { shape rectangle color primary } }")
	gc.P("  element module { style { shape rectangle color indigo } }")
	gc.P("  element store { style { shape cylinder color amber } }")
	gc.P("  element event { style { shape queue color green } }")
	gc.P("}")
	gc.P()
	gc.P("model {")
	for _, n := range svcNames {
		si := svcMap[n]
		kind := "service"
		if si.internal {
			kind = "module"
		}
		summary := strings.ReplaceAll(si.summary, "'", "")
		gc.P(fmt.Sprintf("  %s = %s '%s' {", safeID(si.fullName), kind, si.shortName))
		if summary != "" {
			gc.P(fmt.Sprintf("    description '%s'", summary))
		}
		gc.P(fmt.Sprintf("    technology 'unit: %s'", si.unit))
		gc.P("  }")
	}
	for _, id := range storeIDs {
		gc.P(fmt.Sprintf("  %s = store '%s' {}", safeID(id), id))
	}
	for _, ev := range graph.Events {
		gc.P(fmt.Sprintf("  %s = event '%s' {}", safeID(ev), shortName(ev)))
	}
	gc.P()
	for _, e := range graph.Edges {
		gc.P(fmt.Sprintf("  %s -> %s '%s'", safeID(e.From), safeID(e.To), e.Label))
	}
	gc.P("}")
	gc.P()
	gc.P("views {")
	gc.P("  view index {")
	gc.P("    title 'Generated Service & Module Topology'")
	gc.P("    include *")
	gc.P("  }")
	gc.P("}")

	return nil
}

func topoSort(names []string, svcMap map[string]*svcInfo) []string {
	var out []string
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var visit func(n string)
	visit = func(n string) {
		if state[n] != 0 {
			return
		}
		state[n] = 1
		for _, dep := range svcMap[n].dependsOn {
			if _, ok := svcMap[dep]; ok {
				visit(dep)
			}
		}
		state[n] = 2
		out = append(out, n)
	}
	for _, n := range names {
		visit(n)
	}
	return out
}

func storeKind(ref string) (string, bool) {
	for _, p := range []string{"db:", "cache:", "mq:", "ext:"} {
		if strings.HasPrefix(ref, p) {
			return strings.TrimSuffix(p, ":"), true
		}
	}
	return "", false
}

func shortName(full string) string {
	if idx := strings.LastIndex(full, "."); idx >= 0 {
		return full[idx+1:]
	}
	return full
}

func safeID(s string) string {
	r := strings.NewReplacer(".", "_", ":", "_", "-", "_", "/", "_", " ", "_")
	return strings.ToLower(r.Replace(s))
}
