package biz

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

func TestLocalTermsUseAllDistinctBits(t *testing.T) {
	if got := identifierSuffixes("id-02 log.01 id-02 abc_03"); !slices.Equal(got, []string{"02", "01", "03"}) {
		t.Fatal("identifier probes out of order", got)
	}
	var words []string
	for i := range 65 {
		words = append(words, fmt.Sprintf("word%02d", i))
	}
	matches := rankTerms(strings.Join(words, " "))
	if matches.count(strings.Join(words, " ")) != 64 || matches.count(words[63]) != 1 || matches.count(words[64]) != 0 {
		t.Fatal("the last allowed query word must be counted exactly once")
	}
	matches = rankTerms("common common repeated")
	if matches.count("repeated repeated common") != 2 || matches.rank("common", "common common") != .8 {
		t.Fatal(matches)
	}
}

func TestRRFMatchesIndependentPerChannelRanks(t *testing.T) {
	q := searchSet{results: map[int64]*scored{}}
	for i := range 143 {
		id := int64(i)
		q.results[id] = &scored{id: id, raw: i%3 == 0, weight: 1, hit: &retrieve.SearchHit{
			SourceId: fmt.Sprintf("source-%03d", (i*131)%143),
		}, signals: signals{text: float64(i % 5), semantic: float64(i % 4), visual: float64(i % 2)}}
	}
	q.score()
	for _, row := range q.results {
		want := 0.0
		for k, value := range [3]float64{row.text, row.semantic, row.visual} {
			if value == 0 {
				continue
			}
			rank := 1
			for _, other := range q.results {
				if other.raw != row.raw {
					continue
				}
				score := [3]float64{other.text, other.semantic, other.visual}[k]
				if score > value || score == value && other.hit.SourceId < row.hit.SourceId {
					rank++
				}
			}
			want += 1.0 / float64(60+rank)
		}
		if math.Abs(row.hit.Score-want) > 1e-14 {
			t.Fatalf("row %d scored %g, want %g", row.id, row.hit.Score, want)
		}
	}
}

func TestDeliveredTopKMatchesFullSort(t *testing.T) {
	var rows []*scored
	for i := range 10007 {
		rows = append(rows, &scored{id: int64(i), hit: &retrieve.SearchHit{
			PageKey: fmt.Sprintf("page-%05d", (i*379)%10007), Score: float64(1 + i%9),
		}})
	}
	want := slices.Clone(rows)
	slices.SortFunc(want, rankOrder)
	for _, limit := range []int{0, 1, 2, 7, 50, 100, 10007, 11000} {
		got := topHits(slices.Clone(rows), limit)
		if !slices.Equal(got, want[:min(limit, len(rows))]) {
			t.Fatalf("bounded sort differs at %d", limit)
		}
	}
}

// The first six originals are already covered. Taking only the first four
// raw hits before folding would wrongly empty the supplementary channel.
func TestQuotaTransfersAfterFolding(t *testing.T) {
	q := searchSet{req: &retrieve.SearchKnowledgeRequest{Query: "说明"}, results: map[int64]*scored{}}
	for i := range int64(20) {
		id := fmt.Sprintf("doc-%02d", i)
		ref := id + "@rev#p1"
		q.results[i] = &scored{id: i, raw: true, hit: &retrieve.SearchHit{
			SourceId: id, CitationIds: []string{ref}, Snippet: "说明", Score: float64(20 - i),
		}}
		if i < 6 {
			q.results[i+20] = &scored{id: i + 20, main: 1, hit: &retrieve.SearchHit{
				PageKey: "page/" + id, CitationIds: []string{ref}, Snippet: "操作说明", Score: float64(20 - i),
			}}
		}
	}
	got := q.selectHits(10)
	if len(got.WikiHits) != 6 || len(got.RawHits) != 4 || got.RawHits[0].SourceId != "doc-06" || got.RawHits[3].SourceId != "doc-09" {
		t.Fatal(got)
	}
	q.precise = true
	q.req.Query = "ERR_DEMO_01"
	q.results[0].hit.Title = "ERR_DEMO_01"
	got = q.selectHits(10)
	if len(got.WikiHits) != 5 || len(got.RawHits) != 5 || got.RawHits[0].SourceId != "doc-00" || got.RawHits[1].SourceId != "doc-05" {
		t.Fatal(got)
	}
}

func TestPreciseOddQuotaAndTransfer(t *testing.T) {
	for _, req := range []*retrieve.SearchKnowledgeRequest{{Query: "E_409"}, {ImageData: "picture"}, {ImageAssetId: "asset"}} {
		q, err := newSearch(nil, req)
		if err != nil {
			t.Fatal(err)
		}
		for i := range int64(10) {
			q.results[i] = &scored{raw: i%2 == 0, hit: &retrieve.SearchHit{
				Score: float64(i + 1), CitationIds: []string{fmt.Sprintf("doc-%d@rev#p1", i)},
			}}
		}
		for _, limit := range []int{1, 2, 3, 5, 9} {
			got := q.selectHits(limit)
			if len(got.RawHits) != (limit+1)/2 || len(got.WikiHits) != limit/2 {
				t.Fatalf("request %+v limit %d had %d raw, %d Wiki", req, limit, len(got.RawHits), len(got.WikiHits))
			}
		}
		for i := range int64(5) {
			delete(q.results, 2*i)
		}
		if got := q.selectHits(3); len(got.RawHits) != 0 || len(got.WikiHits) != 3 {
			t.Fatal("unused raw slots must transfer", got)
		}
	}
}

func TestProcedurePrefixPreservesScoreOrder(t *testing.T) {
	q := searchSet{req: &retrieve.SearchKnowledgeRequest{}, results: map[int64]*scored{}}
	for i := range int32(3) {
		q.results[int64(i)] = &scored{hit: &retrieve.SearchHit{
			PageKey: "setup", BlockKey: "steps", StepNo: i + 1, Authoritative: true,
			Score: 1, SourceId: fmt.Sprintf("doc-%d", 3-i),
		}}
	}
	q.results[2].hit.Score = 2
	got := q.selectHits(3).WikiHits
	if len(got) != 3 || got[0].StepNo != 3 || got[1].StepNo != 1 || got[2].StepNo != 2 || !got[0].Authoritative {
		t.Fatal("keep score order and use step number on ties", got)
	}
	got = q.selectHits(2).WikiHits
	if len(got) != 2 || got[0].StepNo != 3 || got[0].Authoritative || !got[1].Authoritative {
		t.Fatal("omitting the second step must invalidate the third", got)
	}
}

func TestFoldingRequiresTheEntireOriginal(t *testing.T) {
	const ref = "doc@rev#p1"
	q := searchSet{req: &retrieve.SearchKnowledgeRequest{Query: "ERR_001"}}
	cover := &retrieve.SearchHit{CitationIds: []string{ref}, Snippet: "说明 ERR_001"}
	for _, test := range []struct {
		name   string
		change func(*scored)
	}{
		{"code", func(row *scored) { row.hit.Snippet += " ERR_001" }},
		{"fresh", func(row *scored) { row.hit.Fresh = true }},
		{"visual", func(row *scored) { row.visual = 1 }},
		{"other anchor", func(row *scored) { row.hit.CitationIds[0] = "doc@rev#p2" }},
		{"other revision", func(row *scored) { row.hit.CitationIds[0] = "doc@v2#p1" }},
		{"reference", func(row *scored) { row.hit.CitationIds = append(row.hit.CitationIds, "doc@rev#p2") }},
		{"media", func(row *scored) { row.hit.AssetIds = []string{"picture"} }},
		{"conditions", func(row *scored) { row.hit.Conditions = map[string]string{"edition": "1"} }},
		{"subject", func(row *scored) { row.hit.Subject = "BI" }},
		{"detail", func(row *scored) { row.hit.Snippet += " 独有细节" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := &scored{raw: true, hit: &retrieve.SearchHit{CitationIds: []string{ref}, Snippet: "说明"}}
			test.change(row)
			if len(q.supplement([]*scored{row}, map[string][]*retrieve.SearchHit{ref: {cover}})) != 1 {
				t.Fatal("lost a nonredundant detail", row.hit)
			}
		})
	}
}
