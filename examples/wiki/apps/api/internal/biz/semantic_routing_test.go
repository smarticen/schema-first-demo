package biz

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func unitAt(value int) []float64 {
	x := float64(value) / million
	return []float64{x, math.Sqrt(1 - x*x)}
}

func TestSemanticRouteDominance(t *testing.T) {
	// The production implementation uses the two highest scores in one
	// pass. Compare with the universal check in Governance.Assistance.
	s := typeSelector{minimum: 700000, gap: 70000}
	ids := []string{"a", "b", "c"}
	scores := []int{-1000000, 0, 630000, 630001, 699999, 700000, 720000, 720001, 790000, 999999, 1000000}
	for _, x := range scores {
		for _, y := range scores {
			for _, z := range scores {
				values := map[string]int{"a": x, "b": y, "c": z}
				checkSemanticChoice(t, s, ids, values)
			}
		}
	}
	got, err := s.choose(ids, map[string][]float64{"a": {1, 0}, "b": {0, 1}}, []float64{1, 0})
	if err == nil || got != "" {
		t.Fatal("an omitted competitor cannot be treated as zero", got)
	}
}

func checkSemanticChoice(t *testing.T, s typeSelector, ids []string, values map[string]int) {
	t.Helper()
	vectors := map[string][]float64{}
	want := ""
	for id, score := range values {
		vectors[id] = unitAt(score)
		accept := score >= s.minimum
		for other, rival := range values {
			if other != id && rival+s.gap > score {
				accept = false
			}
		}
		if accept {
			want = id
		}
	}
	for range 2 {
		got, err := s.choose(ids, vectors, []float64{1, 0})
		if err != nil || want != got {
			t.Fatalf("%v scores %v: choose=%q/%v, want=%q", ids, values, got, err, want)
		}
		slices.Reverse(ids)
	}
}

func TestSemanticClassificationOptIn(t *testing.T) {
	t.Setenv("WIKI_EMBED_URL", "http://localhost/v1/embeddings")
	t.Setenv("WIKI_EMBED_MODEL", "test")
	t.Setenv("WIKI_CLASSIFY_MIN", "")
	if typeSelection() != nil {
		t.Fatal("search alone cannot enable automatic classification")
	}
	for _, v := range []string{"NaN", "-1", "0", "0.0000001", "1.01", "Inf"} {
		if positiveScore(v) != 0 {
			t.Fatal(v)
		}
	}
	text := strings.Repeat("版本名💠", 512)
	if routingExcerpt(text+"尾") != text || routingExcerpt("短文") != "短文" {
		t.Fatal("excerpt must be bounded on a code point boundary")
	}
}
