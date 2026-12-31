package biz

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestLocalModel(t *testing.T) {
	limits := EmbeddingLimits{BatchSize: 10, MaxDimensions: 5000}
	calls, collected := 0, 0
	local := func(_ context.Context, task EmbeddingTask, batch []EmbeddingInput) ([][]float64, error) {
		calls++
		if task != EmbeddingQuery || len(batch) != min(10, 11-collected) {
			t.Fatal("unexpected task or batch size")
		}
		vectors := make([][]float64, len(batch))
		for i, input := range batch {
			if input.Text != "  unchanged " || input.Images[0] != "local-key" {
				t.Fatal("modified input")
			}
			vectors[i] = make([]float64, 5000)
			vectors[i][4999] = 3
			if NormalizeEmbedding(vectors[i]) || !limits.Normalize(vectors[i]) {
				t.Fatal("ignored dimensions")
			}
		}
		return vectors, nil
	}
	effects := SearchEffects{EmbeddingHandler: local}
	var original EmbeddingHandler = effects.Embed
	if _, err := original(t.Context(), EmbeddingQuery, make([]EmbeddingInput, 10)); err == nil || calls != 0 {
		t.Fatal("changed default limits")
	}
	err := BatchEmbeddingsWithLimits(t.Context(), limits, make([]int, 11),
		func(int) (EmbeddingInput, error) {
			return EmbeddingInput{Text: "  unchanged ", Images: []string{"local-key"}}, nil
		},
		func(batch []EmbeddingInput) ([][]float64, error) {
			return limits.Embed(t.Context(), effects.EmbeddingHandler, EmbeddingQuery, batch)
		},
		func(_ int, v []float64, images int) error {
			if len(v) != 5000 || v[4999] != 1 || images != 1 {
				t.Fatal("bad output")
			}
			collected++
			return nil
		})
	if err != nil || calls != 2 || collected != 11 {
		t.Fatal(err, calls, collected)
	}
}

func TestExplicitLimits(t *testing.T) {
	items := []EmbeddingInput{{Text: "x"}}
	unexpected := func(context.Context, EmbeddingTask, []EmbeddingInput) ([][]float64, error) {
		t.Fatal("invalid request reached handler")
		return nil, nil
	}
	for _, limits := range []EmbeddingLimits{{}, {0, 1}, {1, -1}} {
		if _, err := limits.Embed(t.Context(), unexpected, EmbeddingDocument, items); err == nil || limits.Normalize([]float64{1}) {
			t.Fatal("accepted invalid limits")
		}
		if err := BatchEmbeddingsWithLimits(t.Context(), limits, items, nil, nil, nil); err == nil {
			t.Fatal("accepted invalid chunk size or dimensions")
		}
	}
	limits := EmbeddingLimits{BatchSize: 1, MaxDimensions: 2}
	if _, err := limits.Embed(t.Context(), nil, EmbeddingQuery, items); !errors.Is(err, ErrEffectUnavailable) {
		t.Fatal(err)
	}
	if _, err := limits.Embed(t.Context(), unexpected, EmbeddingTask(10), items); err == nil {
		t.Fatal("accepted unknown task")
	}
	if _, err := limits.Embed(t.Context(), unexpected, EmbeddingQuery, make([]EmbeddingInput, 2)); err == nil {
		t.Fatal("accepted oversized batch")
	}
	for _, bad := range [][]float64{nil, {0}, {1, 2, 3}, {math.Inf(1)}, {math.NaN()}, {1e11}} {
		h := func(context.Context, EmbeddingTask, []EmbeddingInput) ([][]float64, error) {
			return [][]float64{bad}, nil
		}
		if got, err := limits.Embed(t.Context(), h, EmbeddingQuery, items); got != nil || err == nil {
			t.Fatalf("returned invalid vector %v", got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	late := func(context.Context, EmbeddingTask, []EmbeddingInput) ([][]float64, error) {
		cancel()
		return [][]float64{{1}}, nil
	}
	for _, h := range []EmbeddingHandler{late, unexpected} {
		if got, err := limits.Embed(ctx, h, EmbeddingQuery, items); got != nil || !errors.Is(err, context.Canceled) {
			t.Fatal(got, err)
		}
	}
}
