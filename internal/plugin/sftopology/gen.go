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
	"google.golang.org/protobuf/types/pluginpb"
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
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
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
	writeLikeC4Model(gc, svcNames, svcMap, units, storeIDs, graph)

	return nil
}

// writeLikeC4Model emits a nested LikeC4 model:
//
//	System Context (index view)
//	  └─ deployment unit
//	       ├─ public service / internal module
//	       ├─ store
//	       └─ domain event
//
// Every unit gets its own scoped view, so the diagram is layered and
// clickable without a hand-written .c4 file.
func writeLikeC4Model(gc *protogen.GeneratedFile, svcNames []string, svcMap map[string]*svcInfo, units map[string][]*svcInfo, storeIDs []string, graph Graph) {
	var unitNames []string
	for u := range units {
		unitNames = append(unitNames, u)
	}
	sort.Strings(unitNames)
	if len(unitNames) == 0 {
		return
	}
	defaultUnit := unitNames[0]
	unitID := func(unit string) string { return "unit_" + safeID(unit) }
	nodeUnit := map[string]string{}
	for _, n := range svcNames {
		nodeUnit[n] = svcMap[n].unit
	}
	for _, id := range storeIDs {
		owner := ""
		for _, n := range svcNames {
			for _, dep := range svcMap[n].dependsOn {
				if dep == id {
					owner = svcMap[n].unit
					break
				}
			}
			if owner != "" {
				break
			}
		}
		if owner == "" {
			owner = defaultUnit
		}
		nodeUnit[id] = owner
	}
	eventOwner := func(ev string) string {
		for _, n := range svcNames {
			for _, emitted := range svcMap[n].emitsEvents {
				if emitted == ev {
					return svcMap[n].unit
				}
			}
		}
		for _, n := range svcNames {
			for _, consumed := range svcMap[n].consumesEvents {
				if consumed == ev {
					return svcMap[n].unit
				}
			}
		}
		return defaultUnit
	}
	unitStores := map[string][]string{}
	for _, id := range storeIDs {
		u := nodeUnit[id]
		unitStores[u] = append(unitStores[u], id)
	}
	unitEvents := map[string][]string{}
	for _, ev := range graph.Events {
		u := eventOwner(ev)
		nodeUnit[ev] = u
		unitEvents[u] = append(unitEvents[u], ev)
	}
	ref := func(id string) (string, bool) {
		if si, ok := svcMap[id]; ok {
			return unitID(si.unit) + "." + safeID(id), true
		}
		if u, ok := nodeUnit[id]; ok {
			return unitID(u) + "." + safeID(id), true
		}
		return "", false
	}

	var b strings.Builder
	b.WriteString("// Code generated by `sf _plugin topology`. DO NOT EDIT.\n")
	b.WriteString("// Layered LikeC4 architecture generated from Protobuf sf.v1 options.\n\n")
	b.WriteString("specification {\n")
	b.WriteString("  element actor { style { shape person color slate } }\n")
	b.WriteString("  element deploymentUnit { style { shape rectangle color slate } }\n")
	b.WriteString("  element service { style { shape rectangle color primary } }\n")
	b.WriteString("  element module { style { shape rectangle color indigo } }\n")
	b.WriteString("  element store { style { shape cylinder color amber } }\n")
	b.WriteString("  element event { style { shape queue color green } }\n")
	b.WriteString("}\n\n")
	b.WriteString("model {\n")
	hasPublic := false
	for _, n := range svcNames {
		if !svcMap[n].internal {
			hasPublic = true
			break
		}
	}
	if hasPublic {
		b.WriteString("  client = actor 'Client (HTTP / gRPC)' {\n")
		b.WriteString("    description '外部调用方（Web / API / gRPC 客户端）'\n")
		b.WriteString("  }\n\n")
	}
	for _, u := range unitNames {
		fmt.Fprintf(&b, "  %s = deploymentUnit '%s' {\n", unitID(u), c4Text(u))
		fmt.Fprintf(&b, "    description '部署单元 %s'\n", c4Text(u))
		services := append([]*svcInfo(nil), units[u]...)
		sort.Slice(services, func(i, j int) bool { return services[i].fullName < services[j].fullName })
		for _, si := range services {
			kind := "service"
			tech := "Go service"
			if si.internal {
				kind = "module"
				tech = "Go internal module"
			}
			if si.domain != "" {
				tech += " | domain: " + si.domain
			}
			if si.owner != "" {
				tech += " | owner: " + si.owner
			}
			fmt.Fprintf(&b, "    %s = %s '%s' {\n", safeID(si.fullName), kind, c4Text(si.shortName))
			if si.summary != "" {
				fmt.Fprintf(&b, "      description '%s'\n", c4Text(si.summary))
			}
			fmt.Fprintf(&b, "      technology '%s'\n", c4Text(tech))
			if slug := serviceDocSlug(si.shortName); slug != "" {
				fmt.Fprintf(&b, "      link /services/%s/ '服务文档'\n", slug)
			}
			b.WriteString("    }\n")
		}
		for _, id := range unitStores[u] {
			kind, _ := storeKind(id)
			fmt.Fprintf(&b, "    %s = store '%s' {\n", safeID(id), c4Text(id))
			fmt.Fprintf(&b, "      description '数据存储引用 %s'\n", c4Text(id))
			fmt.Fprintf(&b, "      technology '%s store'\n", c4Text(kind))
			if strings.HasPrefix(id, "db:") {
				fmt.Fprintf(&b, "      link /database/%s/ '表结构文档'\n", strings.TrimPrefix(id, "db:"))
			}
			b.WriteString("    }\n")
		}
		for _, ev := range unitEvents[u] {
			fmt.Fprintf(&b, "    %s = event '%s' {\n", safeID(ev), c4Text(shortName(ev)))
			fmt.Fprintf(&b, "      description '领域事件 %s'\n", c4Text(ev))
			b.WriteString("    }\n")
		}
		b.WriteString("  }\n\n")
	}
	if hasPublic {
		for _, n := range svcNames {
			if svcMap[n].internal {
				continue
			}
			to, ok := ref(n)
			if !ok {
				continue
			}
			fmt.Fprintf(&b, "  client -> %s 'HTTP / gRPC'\n", to)
		}
	}
	for _, e := range graph.Edges {
		from, okFrom := ref(e.From)
		to, okTo := ref(e.To)
		if !okFrom || !okTo {
			continue
		}
		label := c4Text(e.Label)
		if label == "" {
			label = c4Text(e.Kind)
		}
		fmt.Fprintf(&b, "  %s -> %s '%s'\n", from, to, label)
	}
	b.WriteString("}\n\n")
	b.WriteString("views {\n")
	b.WriteString("  view index {\n")
	b.WriteString("    title 'System Context'\n")
	b.WriteString("    description '系统上下文：部署单元总览（由 sf.v1 选项生成）'\n")
	b.WriteString("    include *\n")
	b.WriteString("  }\n")
	for _, u := range unitNames {
		fmt.Fprintf(&b, "  view %s of %s {\n", unitID(u), unitID(u))
		fmt.Fprintf(&b, "    title '%s 内部拓扑'\n", c4Text(u))
		fmt.Fprintf(&b, "    description '部署单元 %s 内服务、模块、存储与事件依赖'\n", c4Text(u))
		b.WriteString("    include *\n")
		b.WriteString("  }\n")
	}
	b.WriteString("}\n")
	gc.P(b.String())
}

func c4Text(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "'", "’")
	return strings.TrimSpace(s)
}

func serviceDocSlug(name string) string {
	slug := strings.ToLower(strings.TrimSuffix(name, "Service"))
	if slug == "" {
		slug = safeID(name)
	}
	return slug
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
