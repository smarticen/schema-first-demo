package biz

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestDispatchKeepsExactlyTheRequestedScopes(t *testing.T) {
	type identityKey struct{}
	l := refreshLease{id: "first"}
	ctx := context.WithValue(t.Context(), identityKey{}, "one")
	l.request(ctx, false, nil)
	l.request(ctx, true, []string{})
	if l.queued == nil || l.queued.full {
		t.Fatalf("unrequested rebuild: %+v", l.queued)
	}
	ids := []string{"a", "c"}
	l.request(ctx, true, ids)
	ids[0] = "other"
	l.request(ctx, true, []string{"c", "b"})
	latest, cancel := context.WithCancel(context.WithValue(t.Context(), identityKey{}, "two"))
	l.request(latest, false, nil)
	cancel()
	if l.id != "first" || !l.queued.full || !slices.Equal(l.queued.ids, []string{"a", "b", "c"}) {
		t.Fatalf("invalid retry union: %+v", l.queued)
	}
	if l.queued.ctx.Err() != nil || l.queued.ctx.Value(identityKey{}) != "two" {
		t.Fatal("coalesced job inherited another request's issuer or cancellation")
	}
	l.request(ctx, true, []string{"*"})
	l.request(ctx, true, []string{"a"})
	if !l.queued.full || l.queued.ids != nil {
		t.Fatalf("global rebuild lost: %+v", l.queued)
	}
}

func TestRefreshBudget(t *testing.T) {
	t.Setenv("WIKI_REFRESH_TIMEOUT", "35m")
	if refreshBudget() != 35*time.Minute {
		t.Fatal("not using worker setting")
	}
	for _, bad := range []string{"", "-1s", "0", "x"} {
		t.Setenv("WIKI_REFRESH_TIMEOUT", bad)
		if refreshBudget() != 5*time.Minute {
			t.Fatal(bad)
		}
	}
}
