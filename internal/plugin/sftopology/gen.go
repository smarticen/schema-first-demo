// Package sftopology is the built-in multicall protoc plugin (`sf _plugin topology`)
// that emits architecture topology artifacts from the resolved Protobuf architecture model:
//   - topology.mmd  (Mermaid flowchart LR)
//   - topology.json (machine-readable graph + topological order)
//   - reference.json (optional, reference=true)
//   - topology.c4   (LikeC4 architecture model + view)
package sftopology

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"sort"
	"strings"

	sfarchv2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
	"schema-first-demo/internal/plugin"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

// Graph is the JSON schema emitted to topology.json.
type Graph struct {
	Pipelines        []Pipeline `json:"pipelines,omitempty"`
	Nodes            []Node     `json:"nodes"`
	Edges            []Edge     `json:"edges"`
	TopologicalOrder []string   `json:"topological_order"`
	Events           []string   `json:"events"`
}

// Pipeline stages are in dataflow order. TopologicalOrder describes
// constructor dependencies and is independent of asynchronous execution.
type Pipeline struct {
	Entry  string  `json:"entry"`
	Stages []Stage `json:"stages"`
}
type Stage struct {
	Service     string `json:"service"`
	Input       string `json:"input"`
	Output      string `json:"output"`
	Parallelism uint32 `json:"parallelism"`
	Capacity    uint32 `json:"capacity"`
}

type Node struct {
	Behavior        *sfarchv2.BehaviorSpec `json:"behavior,omitempty"`
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	Kind            string                 `json:"kind"` // "service" | "module" | "db" | "cache" | "mq" | "ext" | "event"
	Language        string                 `json:"language,omitempty"`
	DeploymentUnit  string                 `json:"deployment_unit,omitempty"`
	Domain          string                 `json:"domain,omitempty"`
	Owner           string                 `json:"owner,omitempty"`
	Summary         string                 `json:"summary,omitempty"`
	Concurrency     string                 `json:"concurrency,omitempty"`
	StateMode       string                 `json:"state_mode,omitempty"`
	LocalityZone    string                 `json:"locality_zone,omitempty"`
	Supervision     string                 `json:"supervision,omitempty"`
	CodegenBoundary string                 `json:"codegen_boundary,omitempty"`
}

type Edge struct {
	Transport    string `json:"transport,omitempty"`
	Delivery     string `json:"delivery,omitempty"`
	Capacity     uint32 `json:"capacity,omitempty"`
	From         string `json:"from"`
	To           string `json:"to"`
	ChannelID    string `json:"channel_id,omitempty"`
	SourcePort   string `json:"source_port,omitempty"`
	TargetPort   string `json:"target_port,omitempty"`
	PartitionKey string `json:"partition_key_expr,omitempty"`
	MessageType  string `json:"message_type,omitempty"`
	Kind         string `json:"kind"` // "depends_on" | "emits" | "consumes" | "channel"
	Label        string `json:"label,omitempty"`
	Interaction  string `json:"interaction,omitempty"`
	Backpressure string `json:"backpressure,omitempty"`
	Locality     string `json:"locality,omitempty"`
	Combinator   string `json:"combinator,omitempty"`
}

type svcInfo struct {
	stage           string
	fullName        string
	shortName       string
	internal        bool
	unit            string
	language        string
	domain          string
	owner           string
	summary         string
	concurrency     string
	stateMode       string
	localityZone    string
	supervision     string
	codegenBoundary string
	dependsOn       []string
	emitsEvents     []string
	consumesEvents  []string
}

// Run executes the plugin over stdin/stdout via protogen.
func Run() error {
	var flags flag.FlagSet
	reference := flags.Bool("reference", false, "include the API, configuration and policy reference")
	language := flags.String("default_language", "go", "go or typescript")
	return plugin.RunPortable(protogen.Options{ParamFunc: flags.Set}, func(gen *protogen.Plugin) error {
		switch *language {
		case "go":
			return generate(gen, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO, *reference)
		case "typescript":
			return generate(gen, sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT, *reference)
		default:
			return fmt.Errorf("unknown default_language %q", *language)
		}
	})
}

// Generate writes topology.mmd, topology.json, and topology.c4 via protogen.
func Generate(gen *protogen.Plugin) error {
	return GenerateForLanguage(gen, sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
}

// GenerateForLanguage is the in-process entry point for standalone app generation.
func GenerateForLanguage(gen *protogen.Plugin, fallback sfarchv2.TargetLanguage) error {
	return generate(gen, fallback, false)
}

func generate(gen *protogen.Plugin, fallback sfarchv2.TargetLanguage, reference bool) error {
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
	svcMap := map[string]*svcInfo{}
	storeNodes := map[string]Node{}
	eventSet := map[string]bool{}
	arch, err := plugin.Architecture(gen, fallback)
	if err != nil {
		return err
	}
	if reference {
		docs, err := ProjectReference(gen, arch)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(docs)
		if err != nil {
			return err
		}
		if _, err := gen.NewGeneratedFile("reference.json", "").Write(raw); err != nil {
			return err
		}
	}
	for _, cell := range arch.Cells {
		si := &svcInfo{
			fullName: cell.FullName, shortName: cell.ShortName, internal: cell.Internal,
			unit: cell.Deployment.Unit, domain: cell.Domain, owner: cell.Owner, summary: cell.Summary,
			language: cell.Deployment.Language.String(), localityZone: cell.Deployment.LocalityZone,
			dependsOn: cell.DependsOn, consumesEvents: cell.ConsumesEvents, emitsEvents: cell.EmitsEvents,
		}
		if cell.HasArchV2 {
			si.concurrency = cell.Concurrency.Model.String()
			si.stateMode = cell.State.AccessMode.String()
			if cell.Supervision.Strategy != 0 {
				si.supervision = cell.Supervision.Strategy.String()
			}
			if cell.CodegenBoundary != 0 {
				si.codegenBoundary = cell.CodegenBoundary.String()
			}
		}
		svcMap[cell.FullName] = si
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
		TopologicalOrder: topoSort(svcNames, arch),
		Events:           []string{},
	}

	// The default language resolves omissions. Explicit deployments in a
	// polyglot project remain visible irrespective of that default.
	plans, _ := arch.LocalPipelines(sfarchv2.TargetLanguage_TARGET_LANGUAGE_GO)
	nodePlans, _ := arch.LocalPipelines(sfarchv2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT)
	plans = append(plans, nodePlans...)
	sort.Slice(plans, func(i, j int) bool { return plans[i].Name < plans[j].Name })
	for _, plan := range plans {
		pipeline := Pipeline{Entry: plan.Name}
		for _, step := range plan.Stages {
			name := step.Cell.FullName
			pipeline.Stages = append(pipeline.Stages, Stage{Service: name, Input: step.Input.MessageType, Output: step.Output.MessageType, Parallelism: step.Parallelism, Capacity: step.Capacity})
			svcMap[name].stage = fmt.Sprintf("parallelism %d, capacity %d", step.Parallelism, step.Capacity)
		}
		graph.Pipelines = append(graph.Pipelines, pipeline)
	}
	units := map[string][]*svcInfo{}
	for _, n := range svcNames {
		si := svcMap[n]
		kind := "service"
		if si.internal {
			kind = "module"
		}
		graph.Nodes = append(graph.Nodes, Node{
			ID:              si.fullName,
			Behavior:        arch.CellByFullName[n].Behavior,
			Name:            si.shortName,
			Kind:            kind,
			DeploymentUnit:  si.unit,
			Language:        si.language,
			Domain:          si.domain,
			Owner:           si.owner,
			Summary:         si.summary,
			Concurrency:     si.concurrency,
			StateMode:       si.stateMode,
			LocalityZone:    si.localityZone,
			Supervision:     si.supervision,
			CodegenBoundary: si.codegenBoundary,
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

	// Explicit channels carry transport semantics even when the same cells
	// also have a constructor dependency.
	for _, ch := range arch.Channels {
		if ch.Synthetic || ch.Src.Cell == "" || ch.Dst.Cell == "" || ch.Src.Cell == "external" || ch.Dst.Cell == "external" {
			continue
		}
		edge := Edge{
			From:      ch.Src.Cell,
			To:        ch.Dst.Cell,
			Kind:      "channel",
			ChannelID: ch.ID, MessageType: ch.MessageType,
			SourcePort: ch.Src.Port, TargetPort: ch.Dst.Port, PartitionKey: ch.PartitionKeyExpr,
			Label: channelLabel(ch),
		}
		if ch.Interaction != sfarchv2.InteractionKind_INTERACTION_KIND_UNSPECIFIED {
			edge.Interaction = ch.Interaction.String()
		}
		if ch.Transport != 0 {
			edge.Transport = ch.Transport.String()
		}
		if ch.Delivery != 0 {
			edge.Delivery = ch.Delivery.String()
		}
		if ch.Backpressure.IsBounded() {
			edge.Capacity = ch.Backpressure.Capacity
			edge.Backpressure = fmt.Sprintf("%s(%d)", ch.Backpressure.Kind.String(), ch.Backpressure.Capacity)
		}
		if ch.Locality != sfarchv2.LocalityMode_LOCALITY_MODE_UNSPECIFIED {
			edge.Locality = ch.Locality.String()
		}
		if ch.Combinator != sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_UNSPECIFIED {
			edge.Combinator = ch.Combinator.String()
		}
		graph.Edges = append(graph.Edges, edge)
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
	ids := diagramIDs(unitNames, graph.Nodes)
	for _, u := range unitNames {
		gm.P(fmt.Sprintf("  subgraph %s[%q]", ids.units[u], u))
		for _, si := range units[u] {
			if si.internal {
				label := si.shortName + " (internal)"
				if si.stage != "" {
					label = si.shortName + " (" + si.stage + ")"
				}
				gm.P(fmt.Sprintf("    %s[%q]", ids.nodes[si.fullName], label))
			} else {
				gm.P(fmt.Sprintf("    %s([%q])", ids.nodes[si.fullName], si.shortName))
			}
		}
		gm.P("  end")
	}
	for _, id := range storeIDs {
		gm.P(fmt.Sprintf("  %s[(%q)]", ids.nodes[id], id))
	}
	for _, ev := range graph.Events {
		gm.P(fmt.Sprintf("  %s((%q))", ids.nodes[ev], shortName(ev)))
	}
	for _, e := range graph.Edges {
		switch e.Kind {
		case "emits":
			gm.P(fmt.Sprintf("  %s -. emits .-> %s", ids.nodes[e.From], ids.nodes[e.To]))
		case "consumes":
			gm.P(fmt.Sprintf("  %s -. consumes .-> %s", ids.nodes[e.From], ids.nodes[e.To]))
		default:
			gm.P(fmt.Sprintf("  %s -->|%s| %s", ids.nodes[e.From], e.Label, ids.nodes[e.To]))
		}
	}

	// 3. topology.c4 (LikeC4)
	gc := gen.NewGeneratedFile("topology.c4", "")
	writeLikeC4Model(gc, svcNames, svcMap, units, storeIDs, graph, ids)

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
func writeLikeC4Model(gc *protogen.GeneratedFile, svcNames []string, svcMap map[string]*svcInfo, units map[string][]*svcInfo, storeIDs []string, graph Graph, ids diagramNames) {
	var unitNames []string
	for u := range units {
		unitNames = append(unitNames, u)
	}
	sort.Strings(unitNames)
	if len(unitNames) == 0 {
		return
	}
	defaultUnit := unitNames[0]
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
			return ids.units[si.unit] + "." + ids.nodes[id], true
		}
		if u, ok := nodeUnit[id]; ok {
			return ids.units[u] + "." + ids.nodes[id], true
		}
		return "", false
	}

	var b strings.Builder
	b.WriteString("// Code generated by `sf _plugin topology`. DO NOT EDIT.\n")
	b.WriteString("// Layered LikeC4 architecture generated from Protobuf contracts.\n\n")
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
		fmt.Fprintf(&b, "  %s = deploymentUnit '%s' {\n", ids.units[u], c4Text(u))
		fmt.Fprintf(&b, "    description '部署单元 %s'\n", c4Text(u))
		services := append([]*svcInfo(nil), units[u]...)
		sort.Slice(services, func(i, j int) bool { return services[i].fullName < services[j].fullName })
		for _, si := range services {
			kind := "service"
			language := strings.TrimPrefix(si.language, "TARGET_LANGUAGE_")
			switch language {
			case "GO":
				language = "Go"
			case "TYPESCRIPT":
				language = "TypeScript"
			case "RUST":
				language = "Rust"
			case "JAVA":
				language = "Java"
			case "PYTHON":
				language = "Python"
			case "CPP":
				language = "C++"
			}
			tech := language + " service"
			if si.internal {
				kind = "module"
				tech = language + " internal module"
			}
			if si.stage != "" {
				tech += " | " + si.stage
			}
			if si.domain != "" {
				tech += " | domain: " + si.domain
			}
			if si.owner != "" {
				tech += " | owner: " + si.owner
			}
			fmt.Fprintf(&b, "    %s = %s '%s' {\n", ids.nodes[si.fullName], kind, c4Text(si.shortName))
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
			fmt.Fprintf(&b, "    %s = store '%s' {\n", ids.nodes[id], c4Text(id))
			fmt.Fprintf(&b, "      description '数据存储引用 %s'\n", c4Text(id))
			fmt.Fprintf(&b, "      technology '%s store'\n", c4Text(kind))
			if strings.HasPrefix(id, "db:") {
				fmt.Fprintf(&b, "      link /database/%s/ '表结构文档'\n", url.PathEscape(strings.TrimPrefix(id, "db:")))
			}
			b.WriteString("    }\n")
		}
		for _, ev := range unitEvents[u] {
			fmt.Fprintf(&b, "    %s = event '%s' {\n", ids.nodes[ev], c4Text(shortName(ev)))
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
		fmt.Fprintf(&b, "  view %s of %s {\n", ids.units[u], ids.units[u])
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

func topoSort(names []string, arch *archir.Architecture) []string {
	// Includes both projected depends_on and explicit synchronous channels.
	// Feedback and asynchronous edges do not order construction.
	deps := make(map[string][]string)
	for _, ch := range arch.Channels {
		if arch.IsSyncEdge(ch) {
			deps[ch.Src.Cell] = append(deps[ch.Src.Cell], ch.Dst.Cell)
		}
	}
	var out []string
	visited := make(map[string]bool)
	var visit func(n string)
	visit = func(n string) {
		if visited[n] {
			return
		}
		visited[n] = true
		sort.Strings(deps[n])
		for _, dep := range deps[n] {
			visit(dep)
		}
		out = append(out, n)
	}
	for _, n := range names {
		visit(n)
	}
	return out
}

func storeKind(ref string) (string, bool) {
	for _, p := range []string{"db:", "cache:", "mq:", "ext:", "log:", "kv:"} {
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

func channelLabel(ch *archir.Channel) string {
	label := strings.TrimPrefix(ch.Interaction.String(), "INTERACTION_KIND_")
	if ch.Interaction == sfarchv2.InteractionKind_INTERACTION_KIND_UNSPECIFIED {
		label = "channel"
	}
	switch ch.Combinator {
	case sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_FEEDBACK:
		label += " / FEEDBACK"
	case sfarchv2.CompositionCombinator_COMPOSITION_COMBINATOR_PIPELINE:
		label += " / PIPELINE"
		if ch.Backpressure.Kind == sfarchv2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_BLOCK {
			label += fmt.Sprintf(" queue %d", ch.Backpressure.Capacity)
		}
	}
	if ch.Backpressure.IsRingBuffer() {
		label += fmt.Sprintf(" ring:%d", ch.Backpressure.Capacity)
	}
	if ch.Locality == sfarchv2.LocalityMode_LOCALITY_MODE_MOVE_COMPUTE_TO_DATA {
		label += " near-data"
	}
	return label
}

type diagramNames struct {
	nodes, units map[string]string
}

// Case folding and replacing punctuation can merge different packages or
// deployment units. Allocate once in stable order for every declaration and
// reference in both diagrams. JSON always keeps the original identities.
func diagramIDs(units []string, nodes []Node) diagramNames {
	names := diagramNames{nodes: make(map[string]string), units: make(map[string]string)}
	used := map[string]bool{"client": true, "end": true, "index": true}
	claim := func(raw string) string {
		base := safeID(raw)
		id := base
		for i := 2; used[id]; i++ {
			id = fmt.Sprintf("%s_%d", base, i)
		}
		used[id] = true
		return id
	}
	for _, unit := range units {
		names.units[unit] = claim("unit_" + unit)
	}
	for _, n := range nodes {
		names.nodes[n.ID] = claim(n.ID)
	}
	return names
}

func safeID(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, strings.ToLower(s))
}
