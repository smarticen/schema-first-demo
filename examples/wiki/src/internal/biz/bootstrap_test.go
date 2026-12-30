package biz

import (
	"fmt"
	"slices"
	"testing"
)

// A weakly connected component bigger than a work window can be prepared
// in parts. Its links must be visible at exactly one commit.
func TestBootstrapOversizedCycle(t *testing.T) {
	var keys []string
	graph := map[string][]string{}
	for i := range importPageBudget + 1 {
		keys = append(keys, fmt.Sprint(i))
	}
	for i, key := range keys {
		next := keys[(i+1)%len(keys)]
		graph[key] = append(graph[key], next)
		graph[next] = append(graph[next], key)
	}
	all := append([]string{"before", "released"}, keys...)
	all = append(all, "after")
	result := packComponents(all, graph, func(key string) bool { return key == "released" })
	if len(result) != 3 || !slices.Equal(result[0], []string{"before"}) || !slices.Equal(result[2], []string{"after"}) {
		t.Fatal(result)
	}
	cycle := result[1]
	if len(cycle) != len(keys) {
		t.Fatal("cycle was split", result)
	}
	for _, node := range keys {
		if !slices.Contains(cycle, node) {
			t.Fatal("missing", node)
		}
	}
}
