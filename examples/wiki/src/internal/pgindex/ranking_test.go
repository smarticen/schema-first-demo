package pgindex

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"testing"
)

// These are controlled numerical inputs, not model outputs. Cross a sync
// batch boundary and exercise the same dimensionality as Chinese CLIP.
// The full application tests separately check model retrieval and RRF.
const ringSize = 192

func circleVector(position float64) []float32 {
	angle := position * 2 * math.Pi / ringSize
	vector := make([]float32, 512)
	vector[0], vector[511] = float32(math.Cos(angle)), float32(math.Sin(angle))
	return vector
}

func referenceSimilarity(a, b []float32) float64 {
	var xy, xx, yy float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		xy += x * y
		xx += x * x
		yy += y * y
	}
	return xy / math.Sqrt(xx*yy)
}

func orderedIDs(scores map[int64]float64) []int64 {
	ids := make([]int64, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b int64) int {
		return cmp.Compare(scores[b], scores[a])
	})
	return ids
}

func verifyChannel(t *testing.T, docs map[int64]Row, q Query, signals []Signal, channel string) (int, float64) {
	t.Helper()
	want := map[int64]float64{}
	text := map[int64]bool{}
	for id, row := range docs {
		if row.Channel != channel {
			continue
		}
		if score := referenceSimilarity(q.Vector, row.Embedding); score >= q.Threshold {
			want[id] = score
		}
		if row.Title == q.Terms && (q.LexicalIDs == nil || slices.Contains(q.LexicalIDs, id)) {
			text[id] = true
		}
	}
	got := map[int64]float64{}
	var maxError float64
	for _, hit := range signals {
		if docs[hit.ID].Channel != channel {
			continue
		}
		if hit.Text > 0 {
			if !text[hit.ID] {
				t.Fatalf("unexpected lexical document %d", hit.ID)
			}
			delete(text, hit.ID)
			continue
		}
		if _, seen := got[hit.ID]; seen {
			t.Fatalf("duplicate vector result %d", hit.ID)
		}
		got[hit.ID] = hit.Semantic
		maxError = max(maxError, math.Abs(want[hit.ID]-hit.Semantic))
	}
	if len(text) != 0 || len(want) < 10 || !slices.Equal(orderedIDs(got), orderedIDs(want)) || maxError > 2e-6 {
		t.Fatalf("%s missing lexical=%v, cosine error=%g, order=%v, expected=%v",
			channel, text, maxError, orderedIDs(got), orderedIDs(want))
	}
	return len(got), maxError
}

func TestPostgresExactCosineRanking512(t *testing.T) {
	idx := testIndex(t)
	cut := testCut(t, idx)
	source := &testSource{token: cut.Snapshot, docs: map[int64]Row{}}
	for i := range ringSize {
		id := int64(i + 1)
		title := "other"
		if i%5 == 0 {
			title = "guide"
		}
		source.docs[id] = Row{ID: id, Stamp: fmt.Sprint(i), Channel: []string{"raw", "wiki"}[i%2],
			Title: title, Embedding: circleVector(float64(i))}
	}
	if err := idx.Sync(t.Context(), cut, source); err != nil {
		t.Fatal(err)
	}
	var lists, scores int
	var maxError float64
	// Offset from the sample positions to avoid ties. A lexical subset
	// can change the full-text hits, never the eligible semantic order.
	for _, position := range []float64{0.37, 50.21, 126.39, 190.79} {
		for _, ids := range [][]int64{nil, {}, {1, 16, 31, 121, 146, 181}} {
			q := Query{Terms: "guide", Vector: circleVector(position), Threshold: 0.72, LexicalIDs: ids}
			signals, err := idx.Candidates(t.Context(), cut, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, channel := range []string{"raw", "wiki"} {
				n, delta := verifyChannel(t, source.docs, q, signals, channel)
				maxError = max(maxError, delta)
				lists++
				scores += n
			}
		}
	}
	t.Logf("synthetic vectors: %d channel rankings, %d scores, maximum absolute cosine error %.3g", lists, scores, maxError)
}
