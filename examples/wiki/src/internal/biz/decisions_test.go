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
	if !createPageVersion("", "entity") || !createPageVersion("existing", "record") ||
		createPageVersion("existing", "entity") || createPageVersion("existing", "") {
		t.Fatal("only records and first publications get a new page ID")
	}
	if !mayRecordPublication(0) || mayRecordPublication(1) ||
		refreshStatus(true) != "failed" || refreshStatus(false) != "succeeded" {
		t.Fatal("incorrect publication or refresh status")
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
