// Package rbac resolves the role bindings supplied by the application.
package rbac

import (
	"slices"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	defaultrolemanager "github.com/casbin/casbin/v3/rbac/default-role-manager"
)

type grant struct {
	roles, permissions []string
}

// The policy is static. Resolve it with Casbin once, never caching user
// identities or scoped membership. Invalid generated policies fail at startup.
var grants = compilePolicy()

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func compilePolicy() map[string]grant {
	m := must(model.NewModelFromString(`
[request_definition]
r = sub, obj
[policy_definition]
p = sub, obj
[role_definition]
g = _, _
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj
`))
	e := must(casbin.NewEnforcer(m))
	names := []string{
		"account",
		"admin",
		"compiler",
		"editor",
		"owner",
		"viewer",
	}
	// A valid inheritance chain can span every declared role.
	e.SetRoleManager(defaultrolemanager.NewRoleManager(len(names)))
	must(e.AddPolicies([][]string{
		{"account", "space:create"},
		{"account", "space:join"},
		{"account", "space:read"},
		{"admin", "refresh:trigger"},
		{"admin", "schema:write"},
		{"admin", "source:read"},
		{"admin", "source:sync"},
		{"admin", "source:write"},
		{"admin", "space:token"},
		{"admin", "space:write"},
		{"compiler", "wiki:publish"},
		{"editor", "wiki:write"},
		{"owner", "space:delete"},
		{"viewer", "refresh:read"},
		{"viewer", "retrieval:read"},
		{"viewer", "schema:read"},
		{"viewer", "space:read"},
		{"viewer", "wiki:read"},
	}))
	must(e.AddGroupingPolicies([][]string{
		{"admin", "editor"},
		{"editor", "viewer"},
		{"owner", "admin"},
	}))

	index := make(map[string]grant, len(names))
	for _, name := range names {
		parents := must(e.GetImplicitRolesForUser(name))
		slices.Sort(parents)
		var permissions []string
		for _, policy := range must(e.GetImplicitPermissionsForUser(name)) {
			permissions = append(permissions, policy[1])
		}
		slices.Sort(permissions)
		index[name] = grant{append([]string{name}, parents...), slices.Compact(permissions)}
	}
	return index
}

func unique(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := values[:0]
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

// Expand combines role-derived and direct grants without modifying the
// caller's slices. Explicit grants stay first. Unknown roles add no permissions.
func Expand(roles, permissions []string) ([]string, []string) {
	if len(roles) == 1 && len(permissions) == 0 {
		if g, ok := grants[roles[0]]; ok {
			return slices.Clone(g.roles), slices.Clone(g.permissions)
		}
	}
	expanded, allowed := slices.Clone(roles), slices.Clone(permissions)
	for _, role := range roles {
		g := grants[role]
		expanded = append(expanded, g.roles...)
		allowed = append(allowed, g.permissions...)
	}
	return unique(expanded), unique(allowed)
}

// Permissions returns the effective permissions of the supplied roles.
func Permissions(roles ...string) []string {
	_, permissions := Expand(roles, nil)
	return permissions
}

// HasPermission checks a role outside an RPC, for example on a live stream.
func HasPermission(role, permission string) bool {
	_, ok := slices.BinarySearch(grants[role].permissions, permission)
	return ok
}
