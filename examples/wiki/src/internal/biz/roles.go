package biz

import (
	_ "embed"
	"slices"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	stringadapter "github.com/casbin/casbin/v3/persist/string-adapter"
)

// The policy grants permissions to roles. Space membership is resolved from
// storage for every request, including live edits. Never cache user grants.
//
//go:embed roles.csv
var rolePolicy string

// Only these roles may be assigned by invitation or membership changes.
// Adding a policy subject must never make it assignable by accident.
var assignableRoles = []string{"viewer", "editor", "admin"}

func ValidRole(role string) bool { return slices.Contains(assignableRoles, role) }

// Materialize the small, immutable role matrix once. The same grants feed
// Kratos middleware, session responses and the live document handler.
var roleGrants = loadRoleGrants()

func loadRoleGrants() map[string][]string {
	m, err := model.NewModelFromString(`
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
`)
	if err != nil {
		panic(err)
	}
	e, err := casbin.NewEnforcer(m, stringadapter.NewAdapter(rolePolicy))
	if err != nil {
		panic(err)
	}
	// Include roles whose permissions are entirely inherited.
	roles := slices.Concat(assignableRoles, []string{"owner", "account"})
	permissions, err := e.GetAllObjects()
	if err != nil {
		panic(err)
	}
	grants := make(map[string][]string, len(roles))
	for _, role := range roles {
		for _, permission := range permissions {
			ok, err := e.Enforce(role, permission)
			if err != nil {
				panic(err)
			}
			if ok {
				grants[role] = append(grants[role], permission)
			}
		}
	}
	return grants
}

func accountPermissions() []string { return slices.Clone(roleGrants["account"]) }

func memberPermissions(role string) []string {
	if role != "owner" && !ValidRole(role) {
		return nil
	}
	return slices.Clone(roleGrants[role])
}
