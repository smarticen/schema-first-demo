package semantics

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/archir"
)

// Grant keeps declaration order for the binary certificate. Effective lists
// are sets in canonical order, independent of the generator's DFS.
type Grant struct {
	Name               string
	Direct, Parents    []string
	Permissions, Roles []string
}

// Each walk starts at one assigned role and collects reachable declarations.
// A cycle is seen at least once from a member of the cycle.
func readGrants(specs []*v2.RoleSpec) ([]Grant, error) {
	byName := make(map[string]*v2.RoleSpec, len(specs))
	for _, r := range specs {
		if r.GetName() == "" || byName[r.Name] != nil {
			return nil, fmt.Errorf("invalid or duplicate role %q", r.GetName())
		}
		byName[r.Name] = r
	}
	var grants []Grant
	for _, r := range specs {
		visited := map[string]bool{r.Name: true}
		perms := make(map[string]bool)
		queue := []*v2.RoleSpec{r}
		for i := 0; i < len(queue); i++ {
			for _, p := range queue[i].Permissions {
				perms[p] = true
			}
			for _, parent := range queue[i].Inherits {
				switch {
				case parent == r.Name:
					return nil, fmt.Errorf("inheritance cycle at role %q", parent)
				case byName[parent] == nil:
					return nil, fmt.Errorf("unknown parent role %q", parent)
				case !visited[parent]:
					visited[parent] = true
					queue = append(queue, byName[parent])
				}
			}
		}
		grants = append(grants, Grant{
			Name: r.Name, Direct: slices.Clone(r.Permissions), Parents: slices.Clone(r.Inherits),
			Permissions: slices.Sorted(maps.Keys(perms)), Roles: slices.Sorted(maps.Keys(visited)),
		})
	}
	return grants, nil
}

func (s *Source) checkGrants(set archir.RoleSet) error {
	if s.RoleFile != set.File || len(s.Grants) != len(set.Roles) {
		return fmt.Errorf("role declarations changed (expected %d from %q)", len(s.Grants), s.RoleFile)
	}
	for _, g := range s.Grants {
		i, found := slices.BinarySearchFunc(set.Roles, g.Name, func(r archir.Role, name string) int {
			return strings.Compare(r.Name, name)
		})
		if !found {
			return fmt.Errorf("missing role %q", g.Name)
		}
		r := set.Roles[i]
		if !slices.Equal(slices.Sorted(slices.Values(g.Direct)), r.Permissions) ||
			!slices.Equal(slices.Sorted(slices.Values(g.Parents)), r.Inherits) ||
			!slices.Equal(g.Permissions, r.EffectivePermissions) || !slices.Equal(g.Roles, r.EffectiveRoles) {
			return fmt.Errorf("role %q declaration or effective grants changed", g.Name)
		}
	}
	return nil
}
