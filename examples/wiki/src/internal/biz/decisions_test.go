package biz

import "testing"

func TestIncrementalPublication(t *testing.T) {
	for _, tc := range []struct {
		name              string
		full              bool
		previous, current string
		schema            int64
		skip, reuse       bool
	}{
		{"first", false, "", "v1", 1, false, false},
		{"source changed", false, "v1", "v2", 1, false, false},
		{"schema changed", false, "v1", "v1", 2, true, false},
		{"unchanged", false, "v1", "v1", 1, true, true},
		{"forced", true, "v1", "v1", 1, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if skipSync(tc.full, tc.previous, tc.current) != tc.skip {
				t.Errorf("expected skip=%t", tc.skip)
			}
			if reusePublication(tc.full, tc.previous, tc.current, 1, tc.schema) != tc.reuse {
				t.Errorf("expected reuse=%t", tc.reuse)
			}
		})
	}
	if !createPageVersion("") || createPageVersion("existing") {
		t.Fatal("a revised event or entity must reuse the same page")
	}
	if !mayRecordPublication(0) || mayRecordPublication(1) {
		t.Fatal("incorrect publication status")
	}
}

func TestRefreshDecisionAfterCommit(t *testing.T) {
	for _, state := range []string{"pending", "failed", "partial", "succeeded", "unknown"} {
		if got, err := refreshStatus(state, false, true, false); err == nil || got != state {
			t.Errorf("unexpected late completion from %s: %s, %v", state, got, err)
		}
	}
	run, err := newRefreshRun("id", "space", "queued")
	if err != nil || run.State != "running" {
		t.Fatalf("initial receipt: %+v, %v", run, err)
	}
	for _, published := range []bool{false, true} {
		for _, pending := range []bool{false, true} {
			want := map[bool]string{true: "partial", false: "failed"}[published]
			if got, err := refreshStatus(run.State, true, published, pending); err != nil || got != want {
				t.Errorf("interrupted published=%t pending=%t: got %s, want %s", published, pending, got, want)
			}
			want = map[bool]string{true: "partial", false: "succeeded"}[pending]
			if got, err := refreshStatus(run.State, false, published, pending); err != nil || got != want {
				t.Errorf("finished published=%t pending=%t: got %s, want %s", published, pending, got, want)
			}
		}
	}
}

func TestDecisionBoundaries(t *testing.T) {
	for _, tc := range []struct{ request, want int }{
		{-1, 0}, {0, 10}, {1, 1}, {100, 100}, {101, 0},
	} {
		if got := searchLimit(tc.request); got != tc.want {
			t.Errorf("searchLimit(%d) = %d, want %d", tc.request, got, tc.want)
		}
	}
	if requiresCron("") || requiresCron("manual") || !requiresCron("0 9 * * *") || !requiresCron("invalid") {
		t.Fatal("custom schedule must be parsed before use")
	}
	if !validInstancePolicy("free", "") || validInstancePolicy("unknown", "x") {
		t.Fatal("free policy accepts empty lists and unknown policies must fail")
	}
	for _, p := range []string{"suggested", "strict"} {
		if validInstancePolicy(p, "") || !validInstancePolicy(p, "x") {
			t.Errorf("policy %s needs a nonempty list", p)
		}
	}
}

func TestRetainScopesNeverWidensClaim(t *testing.T) {
	expired := func(ref string) bool { return ref == "lost" }
	if !retainScopes(&entry{}, expired) {
		t.Fatal("originally unconditional entry was dropped")
	}
	live := &scope{ContextEvidence: []string{"live"}}
	e := &entry{Scopes: []*scope{nil, {ContextEvidence: []string{"live", "lost"}}, live}}
	if !retainScopes(e, expired) || len(e.Scopes) != 1 || e.Scopes[0] != live {
		t.Fatalf("joint context was split or a valid alternative lost: %+v", e.Scopes)
	}
	if retainScopes(e, func(string) bool { return true }) {
		t.Fatal("claim became unconditional after its final scope expired")
	}
}
