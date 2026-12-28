package biz

import (
	"slices"
	"testing"

	"example.com/wiki/api/space/v1/rbac"
)

func TestRoleGrants(t *testing.T) {
	if ValidRole("owner") || ValidRole("account") || ValidRole("unknown") {
		t.Fatal("privileged and unknown roles must never be assignable")
	}
	viewer := []string{"space:read", "wiki:read", "retrieval:read", "refresh:read", "schema:read"}
	editor := slices.Concat(viewer, []string{"wiki:write"})
	admin := slices.Concat(editor, []string{"space:write", "space:token", "source:read", "source:write", "source:sync", "schema:write", "refresh:trigger"})
	for role, want := range map[string][]string{
		"viewer":  viewer,
		"editor":  editor,
		"admin":   admin,
		"owner":   slices.Concat(admin, []string{"space:delete"}),
		"account": {"space:create", "space:join", "space:read"},
		"":        nil, "unknown": nil,
	} {
		got := rbac.Permissions(role)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s grants = %v, want %v", role, got, want)
		}
	}
	// Session and member replies expose a role binding, never derived grants.
	if accountReply(Account{}).Role != "account" {
		t.Fatal("account reply must carry its own role")
	}
}
