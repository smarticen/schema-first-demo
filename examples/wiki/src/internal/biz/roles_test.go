package biz

import (
	"slices"
	"testing"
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
		"account": nil, "": nil, "unknown": nil,
	} {
		got := memberPermissions(role)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s grants = %v, want %v", role, got, want)
		}
	}
	got := accountPermissions()
	slices.Sort(got)
	if !slices.Equal(got, []string{"space:create", "space:join", "space:read"}) {
		t.Errorf("account grants = %v", got)
	}

	// Mutating one request's grants must not change another's.
	memberPermissions("viewer")[0] = "space:delete"
	accountPermissions()[0] = "wiki:write"
	if slices.Contains(memberPermissions("viewer"), "space:delete") || slices.Contains(accountPermissions(), "wiki:write") {
		t.Fatal("request changed the shared Casbin grants")
	}
}
