package goprobe

import (
	"strings"
	"testing"
)

func TestHTTPDispatchEvidence(t *testing.T) {
	// Gorilla's capture groups are positional. A change in variable name
	// cannot make the second template reachable.
	item := observedRoute{"GET", "/v1/items/{id}", "^/v1/items/(?P<v0>[^/]+)[/]?$", ""}
	list := observedRoute{"GET", "/v1/items/list", "^/v1/items/list[/]?$", "/v1/items/list"}
	alias := item
	alias.Path = "/v1/items/{slug}"
	remove := item
	remove.Method = "DELETE"
	numeric := observedRoute{"GET", "/v1/items/{id:[0-9]+}", "^/v1/items/(?P<v0>[0-9]+)[/]?$", ""}
	shadowed := list
	shadowed.Matched = item.Path
	for _, tc := range []struct {
		name string
		got  []observedRoute
		err  string
	}{
		{"concrete first", []observedRoute{list, item}, ""},
		{"disjoint paths", []observedRoute{numeric, list}, ""},
		{"narrower first", []observedRoute{numeric, alias}, ""},
		{"different method", []observedRoute{item, remove}, ""},
		{"concrete shadowed", []observedRoute{item, shadowed}, "unreachable"},
		{"renamed variable", []observedRoute{item, alias}, "shadowed"},
		{"identical variable", []observedRoute{item, item}, "shadowed"},
		{"identical concrete", []observedRoute{list, list}, "shadowed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want []route
			for _, r := range tc.got {
				want = append(want, route{r.Method, r.Path})
			}
			err := compareRoutes(want, tc.got)
			if (err == nil) != (tc.err == "") || err != nil && !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("expected %q, got %v", tc.err, err)
			}
		})
	}
}
