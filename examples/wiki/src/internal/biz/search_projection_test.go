package biz

import (
	"context"
	"database/sql"
	"image"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"example.com/wiki/app/internal/pgindex"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"

	_ "modernc.org/sqlite"
)

// Restrict this test double to the sole statement required by the guard.
type epochReader struct {
	gen.Statements
	db    *sql.DB
	token string
}

func (r epochReader) One(ctx context.Context, q gen.Statement, args ...any) *sql.Row {
	if q != gen.QueryIndexEpoch || len(args) != 1 || args[0] != "a" {
		panic("unexpected epoch read")
	}
	return r.db.QueryRowContext(ctx, "SELECT ?", r.token)
}

func TestProjectionRevalidatedBeforeUse(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, token := range []string{"cut", "new"} {
		q, err := newSearch(epochReader{db: db, token: token}, &retrieve.SearchKnowledgeRequest{SpaceId: "a", Query: "example"})
		if err != nil {
			t.Fatal(err)
		}
		q.projected = &projectionResult{"cut", []pgindex.Signal{{ID: 1, Text: 0.8}, {ID: 1, Semantic: 0.7}}}
		ok, err := q.useProjection(t.Context())
		if err != nil || ok != (token == "cut") {
			t.Fatal(ok, err)
		}
		if ok {
			if q.get(1).text != 0.8 || q.get(1).semantic != 0.7 {
				t.Fatalf("missing signals %v", q.signals)
			}
		} else if len(q.signals) > 0 || q.projected != nil || !strings.Contains(q.mode, "pg-stale") {
			t.Fatal("obsolete proposal was not discarded")
		}
	}
}

func TestRebuiltRowIDsCannotChangeFusionTies(t *testing.T) {
	var reference []string
	for _, ids := range [][3]int64{{1, 2, 3}, {21, 19, 11}, {12, 13, 2}} {
		q := searchSet{results: map[int64]*scored{}}
		for i, id := range ids {
			hit := &retrieve.SearchHit{SourceId: []string{"b", "a", "a"}[i], EntryId: []string{"p1", "p2", "p1"}[i]}
			q.results[id] = &scored{id: id, raw: true, hit: hit, weight: 1, signals: signals{text: 1, semantic: 1}}
		}
		q.score()
		var order []string
		for _, row := range topHits(channelHits(q.results, true), len(q.results)) {
			order = append(order, row.hit.SourceId+":"+row.hit.EntryId)
		}
		if reference == nil {
			reference = []string{"a:p1", "a:p2", "b:p1"}
		}
		if !reflect.DeepEqual(reference, order) {
			t.Fatalf("numeric ids changed rank: %v", order)
		}
	}
}

func TestLocalRankAndModelInput(t *testing.T) {
	words := rankTerms("Err_01 配置")
	heading := words.rank("err 01 配置", "")
	if heading <= words.rank("", "err 01 配置") || heading >= 1 {
		t.Fatal(heading)
	}
	src := image.NewRGBA(image.Rect(0, 0, 768, 128))
	if got := modelFrame(src).Bounds(); got != image.Rect(0, 0, 384, 64) || src.Bounds().Dx() != 768 {
		t.Fatal(got)
	}
	if floatVector(nil) != nil {
		t.Fatal("missing vector must remain SQL NULL")
	}
}

func TestEmbeddingValidationAndWindowPooling(t *testing.T) {
	for _, invalid := range [][]float64{nil, {0, 0}, {math.NaN()}, {math.Inf(1)}, {1e-100}} {
		if normalizeEmbedding(invalid) {
			t.Fatalf("invalid vector passed validation: %v", invalid)
		}
	}
	w := embeddingWindow{vectors: make([][]float64, 2)}
	for _, input := range []struct {
		row, frames int
		vector      []float64
	}{
		{0, 3, []float64{1000, 0}}, {0, 1, []float64{0, 1}}, {1, 0, []float64{0, 4}},
	} {
		if !normalizeEmbedding(input.vector) || w.pool(input.row, input.vector, input.frames) != nil {
			t.Fatal("valid frame could not be pooled")
		}
	}
	if cosine(w.vectors[0], []float64{3, 1}) < 0.999 || cosine(w.vectors[1], []float64{0, 1}) < 0.999 {
		t.Fatal("pool mixed rows or weighted arbitrary provider scale", w.vectors)
	}
	if w.pool(1, []float64{1}, 1) == nil {
		t.Fatal("inconsistent dimension accepted")
	}
}

func TestEmbeddingRejectsIncompatibleReplies(t *testing.T) {
	for _, body := range []string{
		`{"vectors":[[1,0]]}`,
		`{"vectors":[[1,0],[0,0]]}`,
		`{"vectors":[[1,0],[1]]}`,
		`{"vectors":[[1,0],[1e310,1]]}`,
	} {
		endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		e := encoder{endpoint: endpoint.URL, model: "test"}
		_, err := e.encode(t.Context(), []sample{{Text: "a"}, {Text: "b"}})
		endpoint.Close()
		if err == nil {
			t.Fatal("provider error was presented as model output", body)
		}
	}
}

func TestLexicalIdentifierRequiresExactToken(t *testing.T) {
	q := lexicalQuery("ERR_PARAM_ARRAY_01")
	for _, text := range []string{"ERR_PARAM_ARRAY_010", "prefix_ERR_PARAM_ARRAY_01", "err_param_array_01_B"} {
		if got := q.strength(0.5, &retrieve.SearchHit{Snippet: text}); got != 0 {
			t.Fatalf("partial code %q got precision credit %v", text, got)
		}
	}
	if got := q.strength(0.5, &retrieve.SearchHit{Snippet: "报错 `err_param_array_01`，详见日志"}); got <= 100 {
		t.Fatal(got)
	}
	q = lexicalQuery("参数 ERR_PARAM_ARRAY_01 怎么解决")
	if got := q.strength(0.5, &retrieve.SearchHit{Snippet: "报错 ERR_PARAM_ARRAY_01"}); got <= 50 {
		t.Fatal(got)
	}
}

func TestSubjectLookupDependsOnTheActualRawAnchor(t *testing.T) {
	q := &searchSet{req: &retrieve.SearchKnowledgeRequest{}, typed: definitions{
		"notes": {Properties: []*property{{Key: "team", ValueType: "text"}}},
		"guides": {Properties: []*property{
			{Key: "product", ValueType: "relation", TargetType: "catalog", Applicability: true},
			{Key: "edition", ValueType: "text", RefRelationProp: "product.labels", Applicability: true},
		}},
		"catalog": {InstanceList: "FineReport|FR\nFineBI|BI"},
	}}
	if q.namesForFilters() {
		t.Fatal("an unrelated subject type forced a global name scan")
	}
	q.req.Filters = map[string]string{"team": "ops"}
	if q.namesForFilters() {
		t.Fatal("an ordinary field required an identity lookup")
	}
	q.req.Filters = map[string]string{"product": "FR"}
	if !q.namesForFilters() {
		t.Fatal("relation filter dropped alias resolution")
	}
	if aliases := entityNames(q.typed)["catalog"]["finereport"]; len(aliases) != 1 || aliases[0] != "fr" {
		t.Fatal(aliases)
	}
	lookups := subjectLookups{types: q.subjectTypes(), owners: map[string]bool{}}
	routes := []Snapshot{
		{Attributes: map[string]string{"schema_id": "notes"}, Selection: []string{"p1"}},
		{Attributes: map[string]string{"schema_id": "guides"}, Selection: []string{"p2"}},
	}
	if lookups.deferOriginal(indexRow{item: "p1"}, fragment{}, routes) || len(lookups.owners) != 0 {
		t.Fatal("unrelated raw anchor caused a catalog scan")
	}
	if !lookups.deferOriginal(indexRow{item: "p2"}, fragment{}, routes) || len(lookups.owners) != 1 || !lookups.owners["catalog"] || len(lookups.pending) != 1 {
		t.Fatal("referenced catalog or evidence was lost")
	}
}

func scopedProjection(coverage string) *searchSet {
	hit := &retrieve.SearchHit{
		Coverage: coverage, StepNo: 2, Quality: "verified", Authoritative: true,
		CitationIds: []string{"a@1#p1", "b@1#p2", "catalog@1#field/labels"},
		AssetIds:    []string{"a@1#p1", "b@1#p2"},
		Support: []*retrieve.SearchEvidenceGroup{
			{Required: []string{"a@1#p1", "catalog@1#field/labels"}},
			{Required: []string{"b@1#p2", "catalog@1#field/labels"}},
		},
	}
	return &searchSet{
		req:     &retrieve.SearchKnowledgeRequest{Subject: "FineReport"},
		results: map[int64]*scored{1: {id: 1, hit: hit, main: 2, weight: 1, signals: signals{visual: 1, semantic: 1}}},
		sources: map[string]*retrieve.ResolvedSource{"a@1": {SourceId: "a"}, "b@1": {SourceId: "b"}, "catalog@1": {SourceId: "catalog"}},
		latest:  map[string]string{"a": "1", "b": "1", "catalog": "1"},
	}
}

func TestScopeAndSupportBeforeRanking(t *testing.T) {
	for _, coverage := range []string{"unknown", "partial", "excluded"} {
		q := scopedProjection(coverage)
		q.filter()
		if len(q.results) > 0 {
			t.Fatal("unresolved condition yielded a recommendation", coverage)
		}
	}
	for _, cause := range []string{"catalog", "stale", "filter", "covered"} {
		q := scopedProjection("covered")
		switch cause {
		case "catalog":
			q.latest["catalog"] = "2"
		case "stale":
			q.latest["a"] = "2"
		case "filter":
			q.req.SourceId = "b"
		}
		q.filter()
		r := q.results[1]
		if cause == "catalog" {
			if r != nil {
				t.Fatal("superseded shared dependency")
			}
			continue
		}
		if r == nil || r.hit.Authoritative || r.hit.Quality != "quoted" {
			t.Fatal("lost independent quote or inferred a fact", cause, r)
		}
		if cause == "covered" {
			if r.visual != 1 || r.semantic != 1 || len(r.hit.Support) != 2 {
				t.Fatal("lost complete groups", r)
			}
			continue
		}
		if r.main != 1 || r.hit.SourceId != "b" || len(r.hit.Support) != 1 ||
			!reflect.DeepEqual(r.hit.CitationIds, []string{"b@1#p2", "catalog@1#field/labels"}) ||
			!reflect.DeepEqual(r.hit.AssetIds, []string{"b@1#p2"}) || r.visual != 0 || r.semantic != 0 {
			t.Fatal("stale or filtered evidence contributed to another hit", cause, r.hit)
		}
	}
}

func TestLostJointEvidenceCannotPromoteWiki(t *testing.T) {
	q := scopedProjection("covered")
	h := q.results[1].hit
	h.Support[0].Required = append(h.Support[0].Required, "missing@1#p3")
	q.filter()
	q.results[2] = &scored{id: 2, raw: true, main: 1, hit: &retrieve.SearchHit{CitationIds: []string{"a@1#p1"}, Score: 1}}
	q.lifts = map[int64][]int64{2: {1}}
	q.promote()
	if q.results[1].hit.Score != 0 {
		t.Fatal("raw source promoted a Wiki entry after its evidence group disappeared")
	}
}
