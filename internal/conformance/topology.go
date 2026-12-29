package conformance

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/plugin/sftopology"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
)

// Topology checks the machine-readable plugin output against source options.
// Explanatory diagram labels and rendering order are intentionally ignored.
func Topology(root string, s *semantics.Source) error {
	raw, err := os.ReadFile(filepath.Join(root, "topology.json"))
	if err != nil {
		return err
	}
	var g sftopology.Graph
	if err = json.Unmarshal(raw, &g); err != nil {
		return fmt.Errorf("topology.json: %w", err)
	}
	if err = checkGraph(&g, s); err != nil {
		return fmt.Errorf("topology.json: %w", err)
	}
	return nil
}

func checkGraph(g *sftopology.Graph, s *semantics.Source) error {
	ranks := map[string]int{}
	for i, name := range g.TopologicalOrder {
		if _, dup := ranks[name]; dup || s.ByName[name] == nil {
			return fmt.Errorf("invalid constructor order at %q", name)
		}
		ranks[name] = i
	}
	if len(ranks) != len(s.Cells) {
		return fmt.Errorf("incomplete constructor order")
	}
	kinds := map[string]string{}
	events := map[string]bool{}
	var expected []sftopology.Edge
	add := func(kind, from, to string) {
		expected = append(expected, sftopology.Edge{Kind: kind, From: from, To: to})
	}
	for _, c := range s.Cells {
		kinds[c.Name] = "service"
		if c.Internal {
			kinds[c.Name] = "module"
		}
		for _, dep := range c.Depends {
			add("depends_on", c.Name, dep)
			if kind, _, ok := strings.Cut(dep, ":"); ok {
				kinds[dep] = kind
			}
		}
		for _, msg := range c.Emits {
			add("emits", c.Name, msg)
			kinds[msg] = "event"
			events[msg] = true
		}
		for _, msg := range c.Consumes {
			add("consumes", msg, c.Name)
			kinds[msg] = "event"
			events[msg] = true
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(events)), g.Events) {
		return fmt.Errorf("event declarations differ")
	}
	for _, node := range g.Nodes {
		if kinds[node.ID] == "" || node.Kind != kinds[node.ID] {
			return fmt.Errorf("unexpected node or exposure for %q", node.ID)
		}
		if node.Behavior != nil && s.ByName[node.ID] == nil {
			return fmt.Errorf("unexpected behavior for %s", node.ID)
		}
		delete(kinds, node.ID)
		if c := s.ByName[node.ID]; c != nil {
			if !proto.Equal(node.Behavior, c.Cell.GetBehavior()) {
				return fmt.Errorf("invalid behavior contract for %s", c.Name)
			}
			if node.Language != c.Language.String() || node.DeploymentUnit != c.Unit || node.LocalityZone != c.Zone {
				return fmt.Errorf("invalid deployment of %s", c.Name)
			}
			if c.Cell != nil {
				model := cmp.Or(c.Cell.GetConcurrency().GetModel(), v2.ConcurrencyModel_CONCURRENCY_MODEL_STATELESS_PARALLEL)
				if node.Concurrency != model.String() || node.StateMode != c.StateMode.String() ||
					node.Supervision != enumName(c.Cell.GetSupervision().GetStrategy()) ||
					node.CodegenBoundary != enumName(c.Cell.GetCodegenBoundary().GetBoundary()) {
					return fmt.Errorf("invalid execution contract for %s", c.Name)
				}
			} else if node.Concurrency != "" || node.StateMode != "" || node.Supervision != "" || node.CodegenBoundary != "" {
				return fmt.Errorf("unexpected execution contract for %s", c.Name)
			}
		}
	}
	if len(kinds) > 0 {
		return fmt.Errorf("missing nodes %v", slices.Sorted(maps.Keys(kinds)))
	}
	for i, ch := range s.Links {
		if semantics.Boundary(ch) {
			continue
		}
		from, to := ch.Src.Cell, ch.Dst.Cell
		if ch.Interaction == v2.InteractionKind_INTERACTION_KIND_SYNC_RPC && ranks[from] <= ranks[to] {
			return fmt.Errorf("constructor %s precedes %s", from, to)
		}
		if i >= s.Explicit {
			continue
		}
		edge := sftopology.Edge{Kind: "channel", ChannelID: ch.Id, From: from, To: to, MessageType: ch.MessageType,
			SourcePort: ch.Src.Port, TargetPort: ch.Dst.Port, PartitionKey: ch.PartitionKeyExpr,
			Interaction: enumName(ch.Interaction), Delivery: enumName(ch.Delivery), Locality: enumName(ch.Locality),
			Transport: enumName(ch.Transport), Combinator: enumName(ch.Combinator)}
		if q := ch.GetBackpressure(); q.GetKind() >= v2.BackpressureKind_BACKPRESSURE_KIND_BOUNDED_RING_BUFFER_SPSC {
			edge.Capacity = q.Capacity
			edge.Backpressure = fmt.Sprintf("%s(%d)", q.Kind, q.Capacity)
		}
		expected = append(expected, edge)
	}
	counts := map[sftopology.Edge]int{}
	for _, e := range expected {
		counts[e]++
	}
	for _, e := range g.Edges {
		e.Label = ""
		if counts[e] == 0 {
			return fmt.Errorf("unexpected %s edge %s -> %s (%q)", e.Kind, e.From, e.To, e.ChannelID)
		}
		counts[e]--
	}
	if len(g.Edges) != len(expected) {
		return fmt.Errorf("expected %d edges, got %d", len(expected), len(g.Edges))
	}
	var routes []semantics.Route
	for _, r := range g.Pipelines {
		p := semantics.Route{Entry: r.Entry}
		for _, x := range r.Stages {
			p.Stages = append(p.Stages, semantics.Stage(x))
		}
		routes = append(routes, p)
	}
	return semantics.CompareRoutes(s.TopologyRoutes(), routes)
}

func enumName[T interface {
	~int32
	String() string
}](e T) string {
	if e == 0 {
		return ""
	}
	return e.String()
}
