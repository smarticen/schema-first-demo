package biz

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"testing/synctest"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	queries "example.com/wiki/internal/queries"
)

// Exercise the same typed rows, vector encoding and ranking used by both stores.
type embeddingFixture struct {
	Store
	db embeddingQueries
}
type embeddingQueries struct {
	queries.Querier
	token string
	rows  []queries.MatchEmbeddingsRow
}

func (f *embeddingFixture) Dialect() string                   { return "sqlite" }
func (f *embeddingFixture) Q(context.Context) queries.Querier { return &f.db }
func (f *embeddingFixture) InTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (f *embeddingQueries) IndexEpoch(_ context.Context, space string) (string, error) {
	if space != "docs" {
		return "", errors.New("unexpected space")
	}
	return f.token, nil
}
func (f *embeddingQueries) EmbeddingDimension(context.Context, queries.EmbeddingDimensionParams) (int64, error) {
	if len(f.rows) != 0 {
		return int64(len(f.rows[0].Embedding) / 4), nil
	}
	return 0, nil
}
func (f *embeddingQueries) NewEmbedding(_ context.Context, arg queries.NewEmbeddingParams) error {
	if arg.SpaceID != "docs" || arg.Model != "local" {
		return errors.New("unexpected vector target")
	}
	f.rows = append(f.rows, queries.MatchEmbeddingsRow{ID: arg.ID, Embedding: arg.Embedding})
	return nil
}
func (f *embeddingQueries) MatchEmbeddings(_ context.Context, arg queries.MatchEmbeddingsParams) ([]queries.MatchEmbeddingsRow, error) {
	if arg.SpaceID != "docs" || arg.Model != "local" {
		return nil, errors.New("unexpected vector source")
	}
	return f.rows, nil
}

func TestQueryChecksSharedFillDimension(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &embeddingFixture{}
		work := &Workspace{store: f, indexer: &indexWorker{}}
		provider := &encoder{model: "local"}
		key, _ := work.fillTask(t.Context(), "docs", provider, 0)
		commit := make(chan struct{})
		ready := work.indexer.fill.DoChan(key, func() (any, error) {
			<-commit
			f.db.rows = []queries.MatchEmbeddingsRow{{ID: 1, Embedding: encodeVector([]float64{1, 0})}}
			return 1, nil
		})
		// Both queries see an empty index and join the same background fill.
		matching := &searchSet{req: &retrieve.SearchKnowledgeRequest{SpaceId: "docs"}}
		other := &searchSet{req: matching.req}
		go work.applyQueryVector(t.Context(), matching, provider, []float64{1, 0})
		go work.applyQueryVector(t.Context(), other, provider, []float64{1, 0, 0})
		synctest.Wait()
		close(commit)
		if result := <-ready; !result.Shared {
			t.Fatal("queries did not join background fill")
		}
		synctest.Wait()
		if matching.mode != "+multimodal-rrf" || len(matching.semantic) != 2 {
			t.Fatalf("matching query lost semantic ranking: %q", matching.mode)
		}
		if other.mode != "+encoder-mismatch" || other.semantic != nil {
			t.Fatalf("incompatible query retained semantic ranking: %q", other.mode)
		}
	})
}

func TestEmbeddingRejectsSupersededBatch(t *testing.T) {
	f := &embeddingFixture{db: embeddingQueries{token: "second"}}
	work := Workspace{store: f}
	batch := []pendingSample{{id: 1, fragment: fragment{Entry: &entry{}}}, {id: 2, fragment: fragment{Entry: &entry{}}}}
	vectors := [][]float64{{1, 0}, {0, 1}}
	input := embeddingBatch{Space: "docs", Snapshot: "first", Model: "local"}
	if err := work.storeVectors(t.Context(), input, batch, vectors, 2); !errors.Is(err, errEmbeddingStale) || len(f.db.rows) != 0 {
		t.Fatalf("stale batch wrote %d vectors: %v", len(f.db.rows), err)
	}
	input.Snapshot = f.db.token
	if err := work.storeVectors(t.Context(), input, batch, vectors, 2); err != nil || len(f.db.rows) != 2 {
		t.Fatalf("current batch wrote %d vectors: %v", len(f.db.rows), err)
	}
}

func TestLocalCosineRanking512(t *testing.T) {
	// Points on a circle have a closed-form cosine. Alternate raw and Wiki
	// documents, and offset the probes to avoid ties across binary32 rounding.
	const size = 192
	const step = 2 * math.Pi / size
	vector := func(pos float64) []float64 {
		v := make([]float64, 512)
		v[0], v[511] = math.Cos(step*pos), math.Sin(step*pos)
		return v
	}
	f := &embeddingFixture{}
	for i := range size {
		f.db.rows = append(f.db.rows, queries.MatchEmbeddingsRow{ID: int64(i + 1), Embedding: encodeVector(vector(float64(i)))})
	}
	for _, pos := range []float64{0.37, 50.21, 126.39, 190.79} {
		for _, lexical := range [][]int64{nil, {1, 16, 31, 121, 146, 181}} {
			q, err := newSearch(f, &retrieve.SearchKnowledgeRequest{SpaceId: "docs", Query: "guide"})
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range lexical {
				q.get(id).text = 0.5
			}
			q.model, q.semantic, q.threshold = "local", vector(pos), 0.72
			if err := q.vectors(t.Context()); err != nil {
				t.Fatal(err)
			}
			for _, id := range lexical {
				if q.get(id).text != 0.5 {
					t.Fatalf("lost lexical score for %d", id)
				}
			}
			checkCosineRanking(t, q, pos, step, size)
		}
	}
}

func checkCosineRanking(t *testing.T, q *searchSet, pos, step float64, size int) {
	for channel := range 2 {
		var got, want []int64
		expected := func(id int64) float64 { return math.Cos((float64(id-1) - pos) * step) }
		for i := channel; i < size; i += 2 {
			id := int64(i + 1)
			if expected(id) >= q.threshold {
				want = append(want, id)
			}
			if s := q.signals[id]; s != nil && s.semantic != 0 {
				got = append(got, id)
				if math.Abs(s.semantic-expected(id)) > 2e-6 {
					t.Fatalf("id=%d score=%v want=%v", id, s.semantic, expected(id))
				}
			}
		}
		slices.SortFunc(want, func(a, b int64) int { return cmp.Compare(expected(b), expected(a)) })
		slices.SortFunc(got, func(a, b int64) int { return cmp.Compare(q.get(b).semantic, q.get(a).semantic) })
		if len(want) < 10 || !slices.Equal(got, want) {
			t.Fatalf("probe=%v channel=%d order=%v want=%v", pos, channel, got, want)
		}
	}
}
