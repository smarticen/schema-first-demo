package ingest

import (
	"testing"
	"time"
)

func TestParserTimeout(t *testing.T) {
	const fallback = 30 * time.Second
	for value, want := range map[string]time.Duration{
		"": fallback, "300": fallback, "-1s": fallback, "0s": fallback, "6m": fallback,
		" 1m20s ": 80 * time.Second, "5m": 5 * time.Minute,
	} {
		t.Setenv("WIKI_OFFICE_TIMEOUT", value)
		if got := parserTimeout("WIKI_OFFICE_TIMEOUT", fallback); got != want {
			t.Fatalf("%q timeout %v, want %v", value, got, want)
		}
	}
}
