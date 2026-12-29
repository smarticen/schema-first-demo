package goprobe

import (
	"fmt"
	"slices"
	"strings"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/semantics"
)

// Exercise the registrar's actual chain with a synthetic transport and a
// terminal callback. The probe never calls a real RPC or a project's Auth hook.
type challenge struct {
	Operation, Input, Case string
	Permissions, Roles     []string
	Authenticated, Invalid bool
	want                   accessOutcome
}

type accessOutcome struct {
	Calls, Validations, HTTP, Code int
	Reason                         string
}

type accessResult struct {
	semantics.AccessTrial
	Invalid     bool
	Calls, HTTP int
	Connect     *struct {
		Code, Headers, Details int
		Reason                 string
	}
}

func challenges(src *semantics.Source) []challenge {
	var out []challenge
	for _, service := range src.Cells {
		if !service.LocalFile || service.Internal || service.Language != v2.TargetLanguage_TARGET_LANGUAGE_GO {
			continue
		}
		for _, method := range service.Descriptor.GetMethod() {
			op := "/" + service.Name + "/" + method.GetName()
			input := strings.TrimPrefix(method.GetInputType(), ".")
			policy := semantics.MethodPolicy(method)
			// Challenge each identity with the same invalid input. Authentication
			// and RBAC must precede the validator, which precedes scope checks.
			probe := func(label string, auth bool, permissions, roles []string, result accessOutcome) {
				out = append(out, challenge{op, input, label, permissions, roles, auth, true, result})
			}
			allowed := func(label string, auth bool, permissions, roles []string) {
				probe("invalid input: "+label, auth, permissions, roles, accessOutcome{Validations: 1, HTTP: 400, Code: 3, Reason: "VALIDATOR"})
				// On valid input also require a terminal call, or a closed
				// scope gate when the empty request cannot resolve its scope.
				pass := accessOutcome{Calls: 1, Validations: 1}
				if auth && policy.ScopeField != "" {
					pass = accessOutcome{Validations: 1, HTTP: 403, Code: 7, Reason: "SCOPE_DENIED"}
				}
				out = append(out, challenge{op, input, label, permissions, roles, auth, false, pass})
			}
			if policy.Public {
				allowed("public", false, nil, nil)
				continue
			}
			probe("anonymous", false, nil, nil, accessOutcome{HTTP: 401, Code: 16, Reason: "UNAUTHENTICATED"})
			// Permissions are conjunctive. Roles are alternatives.
			foreign := policy.ForeignGrant(src.Grants)
			for _, missing := range policy.Permissions {
				denied := accessOutcome{HTTP: 403, Code: 7, Reason: "PERMISSION_DENIED"}
				// Keep alternatives that do not restore the permission being removed.
				remaining := slices.DeleteFunc(slices.Clone(policy.Roles), func(role string) bool {
					return slices.ContainsFunc(src.Grants, func(g semantics.Grant) bool {
						return g.Name == role && slices.Contains(g.Permissions, missing)
					})
				})
				left := slices.DeleteFunc(slices.Clone(policy.Permissions), func(p string) bool { return p == missing })
				probe("missing "+missing, true, left, remaining, denied)
				// Equal cardinality catches accidental length-only checks.
				other := slices.Clone(policy.Permissions)
				for i, permission := range other {
					if permission == missing {
						other[i] = foreign
					}
				}
				probe("replaced "+missing, true, other, remaining, denied)
			}
			if len(policy.Roles) == 0 {
				allowed("identified", true, policy.Permissions, nil)
			} else {
				denied := accessOutcome{HTTP: 403, Code: 7, Reason: "ROLE_DENIED"}
				probe("no role", true, policy.Permissions, nil, denied)
				probe("foreign role", true, policy.Permissions, []string{foreign}, denied)
				for _, role := range policy.Roles {
					allowed("role "+role, true, policy.Permissions, []string{role})
				}
			}
			// No explicit permissions: exercise actual expansion, including
			// inherited alternatives and permissions-only policies.
			for _, g := range src.Grants {
				label, assigned := "role only "+g.Name, []string{g.Name}
				switch {
				case slices.ContainsFunc(policy.Permissions, func(p string) bool { return !slices.Contains(g.Permissions, p) }):
					probe(label, true, nil, assigned, accessOutcome{HTTP: 403, Code: 7, Reason: "PERMISSION_DENIED"})
				case len(policy.Roles) > 0 && !slices.ContainsFunc(policy.Roles, func(r string) bool { return slices.Contains(g.Roles, r) }):
					probe(label, true, nil, assigned, accessOutcome{HTTP: 403, Code: 7, Reason: "ROLE_DENIED"})
				default:
					allowed(label, true, nil, assigned)
				}
			}
		}
	}
	return out
}

func checkAccess(cases []challenge, got []accessResult, connect bool) ([]semantics.AccessTrial, error) {
	if len(cases) != len(got) {
		return nil, fmt.Errorf("expected %d middleware results, found %d", len(cases), len(got))
	}
	var trials []semantics.AccessTrial
	for i, c := range cases {
		r := got[i]
		if "/"+r.Service+"/"+r.Method != c.Operation || r.Invalid != c.Invalid ||
			r.Authenticated != c.Authenticated || !slices.Equal(c.Permissions, r.Permissions) || !slices.Equal(c.Roles, r.Roles) {
			return nil, fmt.Errorf("policy execution for %s (%s): unexpected request or credentials: %+v", c.Operation, c.Case, r)
		}
		actual := accessOutcome{r.Calls, r.Validations, r.HTTP, r.Code, r.Reason}
		if actual != c.want {
			return nil, fmt.Errorf("policy execution for %s (%s): want %+v, got %+v", c.Operation, c.Case, c.want, actual)
		}
		// Policy errors carry only X-Error-Reason. The probe also verifies
		// that it has exactly one value before returning its header count.
		if connect && r.HTTP != 0 && (r.Connect == nil || r.Connect.Code != r.Code || r.Connect.Reason != r.Reason ||
			r.Connect.Headers != 1 || r.Connect.Details != 0) {
			return nil, fmt.Errorf("policy execution for %s (%s): Connect error differs from gRPC %d %s: %+v", c.Operation, c.Case, r.Code, r.Reason, r.Connect)
		}
		if r.Invalid {
			trials = append(trials, r.AccessTrial)
		}
	}
	return trials, nil
}
