package pgindex

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
)

type testSource struct {
	token  string
	docs   map[int64]Row
	loaded int
	bad    bool
}

func (s *testSource) Current(context.Context, string) (string, error) { return s.token, nil }
func (s *testSource) Keys(context.Context, string) (map[int64]string, error) {
	keys := map[int64]string{}
	for id, row := range s.docs {
		keys[id] = row.Stamp
	}
	return keys, nil
}
func (s *testSource) Read(_ context.Context, _ Cut, ids []int64) ([]Row, error) {
	var result []Row
	for _, id := range ids {
		result = append(result, s.docs[id])
	}
	s.loaded += len(result)
	if s.bad {
		result[0].Stamp = "invalid"
	}
	return result, nil
}

func testIndex(t *testing.T) *Index {
	t.Helper()
	dsn := os.Getenv("WIKI_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set WIKI_TEST_PG_DSN to a test database with the wiki_search migration")
	}
	idx, err := Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(idx.Close)
	return idx
}

func testCut(t *testing.T, idx *Index) Cut {
	t.Helper()
	cut := Cut{uuid.NewString(), "cut1", "model1"}
	t.Cleanup(func() {
		if _, err := idx.pool.Exec(context.Background(), `DELETE FROM wiki_search.heads WHERE space_id=$1`, cut.Space); err != nil {
			t.Error(err)
		}
	})
	return cut
}

func requireSignals(t *testing.T, idx *Index, cut Cut, q Query, want ...Signal) {
	t.Helper()
	got, err := idx.Candidates(t.Context(), cut, q)
	if err != nil || len(got) != len(want) {
		t.Fatalf("wanted %v, received %v (%v)", want, got, err)
	}
	for _, signal := range want {
		if !slices.Contains(got, signal) {
			t.Fatalf("missing %v in %v", signal, got)
		}
	}
}

func TestIsolatedExactPostgres(t *testing.T) {
	idx := testIndex(t)
	a, b := testCut(t, idx), testCut(t, idx)
	source := &testSource{token: a.Snapshot, docs: map[int64]Row{
		1: {1, "a", "wiki", "仪表 表盘", "菜单", []float32{1, 0}},
		2: {2, "b", "raw", "错误 err param 01", "设置", []float32{0, 1}},
		3: {3, "c", "raw", "片段", "文字", nil},
	}}
	ctx := t.Context()
	if err := idx.Sync(ctx, a, source); err != nil {
		t.Fatal(err)
	}
	other := &testSource{token: b.Snapshot, docs: map[int64]Row{
		1: {1, "d", "wiki", "其他 空间", "内容", []float32{0, 1}},
	}}
	if err := idx.Sync(ctx, b, other); err != nil {
		t.Fatal(err)
	}
	query := Query{Terms: "仪表", Vector: []float32{0, 1}, Threshold: 0.95}
	requireSignals(t, idx, a, query, Signal{1, 0.5, 0}, Signal{2, 0, 1})
	scoped := query
	scoped.LexicalIDs = []int64{}
	requireSignals(t, idx, a, scoped, Signal{2, 0, 1})
	scoped.LexicalIDs = []int64{1}
	requireSignals(t, idx, a, scoped, Signal{1, 0.5, 0}, Signal{2, 0, 1})
	requireSignals(t, idx, b, query, Signal{1, 0, 1})
	requireSignals(t, idx, a, Query{Terms: "param | 01"}, Signal{2, float64(float32(2.0 / 3)), 0})
	requireSignals(t, idx, a, Query{Vector: []float32{1, 0}, Threshold: 0.7}, Signal{1, 0, 1})
	requireSignals(t, idx, a, Query{Vector: []float32{1, 1, 1}, Threshold: 0.7})
	a.Model = "model2"
	if _, err := idx.Candidates(ctx, a, query); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	if err := idx.Sync(ctx, a, source); err != nil {
		t.Fatal(err)
	}
	if source.loaded != 6 {
		t.Fatalf("model change reused stale points: %d", source.loaded)
	}
}

func TestProjectionCommitsOneCut(t *testing.T) {
	idx := testIndex(t)
	a := testCut(t, idx)
	src := &testSource{token: a.Snapshot, docs: map[int64]Row{
		1: {1, "one", "raw", "old", "", nil},
		2: {2, "two", "wiki", "lasting", "", nil},
	}}
	ctx := t.Context()
	if err := idx.Sync(ctx, a, src); err != nil {
		t.Fatal(err)
	}
	b := a
	b.Snapshot = "cut2"
	delete(src.docs, 1)
	src.docs[3] = Row{3, "three", "raw", "new", "", nil}
	if err := idx.Sync(ctx, b, src); !errors.Is(err, ErrChanged) {
		t.Fatal("old job should fail", err)
	}
	requireSignals(t, idx, a, Query{Terms: "old | new"}, Signal{1, 0.5, 0})
	src.token, src.bad = b.Snapshot, true
	if err := idx.Sync(ctx, b, src); !errors.Is(err, ErrChanged) {
		t.Fatal("changed row should fail", err)
	}
	requireSignals(t, idx, a, Query{Terms: "old | new"}, Signal{1, 0.5, 0})
	src.bad, src.loaded = false, 0
	if err := idx.Sync(ctx, b, src); err != nil {
		t.Fatal(err)
	}
	if err := idx.Sync(ctx, b, src); err != nil {
		t.Fatal(err)
	}
	if src.loaded != 1 {
		t.Fatalf("unchanged rows reloaded: %d", src.loaded)
	}
	if _, err := idx.Candidates(ctx, a, Query{Terms: "old"}); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	requireSignals(t, idx, b, Query{Terms: "old | new | lasting"}, Signal{2, 0.5, 0}, Signal{3, 0.5, 0})
}
