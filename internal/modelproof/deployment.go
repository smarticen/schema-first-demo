package modelproof

import (
	"fmt"
	"maps"
	"slices"

	"schema-first-demo/internal/archir"
)

// deploymentSlices preserves every service, including imported/remote ones.
// Edge IDs index Graph.allLinks, so parallel links retain their multiplicity
// and both sides refer to the same complete link rather than copied labels.
func deploymentSlices(a *archir.Architecture) string {
	type slice struct {
		placement                 archir.DeploymentSpec
		nodes, outgoing, incoming []int
	}
	units := map[string]*slice{}
	owner := map[string]*slice{}
	for i, c := range a.Cells {
		u := units[c.Deployment.Unit]
		if u == nil {
			u = &slice{placement: c.Deployment}
			units[c.Deployment.Unit] = u
		}
		u.nodes = append(u.nodes, i)
		owner[c.FullName] = u
	}
	// Graph.allLinks orders all non-external links before external ones.
	id := 0
	for _, external := range []bool{false, true} {
		for _, ch := range a.Channels {
			if (ch.Src.Cell == "external" || ch.Dst.Cell == "external") != external {
				continue
			}
			from, to := owner[ch.Src.Cell], owner[ch.Dst.Cell]
			if from != to {
				if from != nil {
					from.outgoing = append(from.outgoing, id)
				}
				if to != nil {
					to.incoming = append(to.incoming, id)
				}
			}
			id++
		}
	}
	return list(slices.Sorted(maps.Keys(units)), func(name string) string {
		u := units[name]
		return fmt.Sprintf("⟨%s,%d,[%s],[%s],[%s]⟩", literal(name), u.placement.Language,
			numbers(u.nodes), numbers(u.outgoing), numbers(u.incoming))
	})
}
