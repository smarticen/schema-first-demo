package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

type signals struct {
	text, visual, semantic float64
	closest                string
	unlinked               bool
}
type scored struct {
	descriptive, reference bool
	id                     int64
	raw                    bool
	hit                    *retrieve.SearchHit
	signals
	weight float64
	main   int // citations directly supporting the item, before scope evidence
}
type searchSet struct {
	referenceBudget int
	filterCatalog   *criteria.Catalog
	input           *assetInput
	projected       *projectionResult
	req             *retrieve.SearchKnowledgeRequest
	db              gen.Statements
	typed           definitions
	topicKeys       map[string]string
	redirected      map[string]string
	signals         map[int64]*signals
	results         map[int64]*scored
	sources         map[string]*retrieve.ResolvedSource
	aliases         map[string][]string
	lifts           map[int64][]int64
	entities        map[string]*subjectValues
	latest          map[string]string
	mirrors         map[string]bool
	unavailable     map[string]bool
	restricted      restrictedLinks
	mountScores     map[int64]map[string]float64
	precise         bool
	queryImage      []float64
	semantic        []float64
	model, mode     string
	threshold       float64
}

func newSearch(db gen.Statements, req *retrieve.SearchKnowledgeRequest) (*searchSet, error) {
	q := &searchSet{req: req, db: db, results: map[int64]*scored{}, signals: map[int64]*signals{},
		aliases: map[string][]string{}, entities: map[string]*subjectValues{}, latest: map[string]string{}, sources: map[string]*retrieve.ResolvedSource{}, lifts: map[int64][]int64{}, mode: "fts5"}
	if len([]rune(req.Query)) > 512 || (req.ImageAssetId != "" && req.ImageData != "") {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	if err := validateQuery(req); err != nil {
		return nil, err
	}
	q.precise = identifier.MatchString(req.Query) || req.ImageData != "" || req.ImageAssetId != ""
	return q, nil
}

func validateQuery(req *retrieve.SearchKnowledgeRequest) error {
	for k, v := range req.Conditions {
		if value, exists := req.Filters[k]; exists && value != v {
			return invalid("同一条件的取值不一致：" + k)
		}
		if k == "" || strings.TrimSpace(v) == "" {
			return invalid("适用条件不能为空")
		}
	}
	for k, v := range req.Filters {
		if k == "" || strings.TrimSpace(v) == "" {
			return invalid("筛选条件不能为空")
		}
	}
	return nil
}

func (q *searchSet) get(id int64) *signals {
	if q.signals[id] == nil {
		q.signals[id] = &signals{}
	}
	return q.signals[id]
}

func (q *searchSet) retrieve(ctx context.Context, work *Workspace) error {
	for _, step := range []func(context.Context) error{q.sourceSelection, q.unavailableVersions, q.text, q.vectors, q.mediaVectors} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	if len(q.signals) == 0 {
		// A structured decision can still need subject aliases and filters
		// even when the independent text/image channel supplied no hits.
		if q.req.Fact != nil {
			return q.metadata(ctx)
		}
		return nil
	}
	for _, step := range []func(context.Context) error{q.reverse, q.metadata, q.prepareRawFilters, q.unavailableLinks, q.rows, q.resolve} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	if err := work.checkSearchCopies(ctx, q); err != nil {
		return err
	}
	q.filter()
	return q.guardStepMounts(ctx, work)
}
func (q *searchSet) text(ctx context.Context) error {
	if err := q.input.validate(ctx); err != nil {
		return err
	}
	match := terms(q.req.Query, true)
	if match == "" && len(q.queryImage) == 0 && q.req.Fact == nil {
		return gen.ErrWikiPageInvalidArgument
	}
	if ok, err := q.useProjection(ctx); err != nil || match == "" {
		return err
	} else if ok {
		return q.mixedTerms(ctx, match)
	}
	words := rankTerms(q.req.Query)
	stmt, args := gen.QueryMatchTerms, []any{match, q.req.SpaceId}
	if code := identifierTerms(q.req.Query); code != "" {
		stmt, args = gen.QueryMatchIdentifier, []any{identifierMatch(code), q.req.SpaceId, code, code}
	}
	return each(ctx, q.db, stmt, func(rows *sql.Rows) error {
		var id int64
		var title, fragment string
		if err := rows.Scan(&id, &title, &fragment); err != nil {
			return err
		}
		q.get(id).text = words.rank(title, fragment)
		return nil
	}, args...)
}

func (q *searchSet) vectors(ctx context.Context) error {
	if len(q.queryImage) > 0 {
		q.mode += "+image-similarity"
		err := q.scanVectors(ctx, gen.QueryMatchImages, func(id int64, v []float64) {
			if score := Similarity(q.queryImage, v); score >= 0.82 {
				q.get(id).visual = score
			}
		}, q.req.SpaceId)
		if err != nil {
			return err
		}
	}
	if len(q.queryImage) > 0 {
		if err := q.moreImages(ctx); err != nil {
			return err
		}
	}
	if q.projected != nil || len(q.semantic) == 0 {
		return nil
	}
	return q.scanVectors(ctx, gen.QueryMatchEmbeddings, func(id int64, v []float64) {
		if score := cosine(q.semantic, v); score >= q.threshold {
			q.get(id).semantic = score
		}
	}, q.req.SpaceId, q.model)
}
func (q *searchSet) moreImages(ctx context.Context) error {
	return each(ctx, q.db, gen.QueryMoreVisuals, func(rows *sql.Rows) error {
		var id int64
		var key string
		var blob []byte
		if err := rows.Scan(&id, &key, &blob); err != nil {
			return err
		}
		if score := Similarity(q.queryImage, decodeVector(blob)); score >= 0.82 && score > q.get(id).visual {
			q.get(id).visual = score
			q.get(id).closest = key
		}
		return nil
	}, q.req.SpaceId)
}
func (q *searchSet) scanVectors(ctx context.Context, stmt gen.Statement, match func(int64, []float64), args ...any) error {
	return each(ctx, q.db, stmt, func(rows *sql.Rows) error {
		var id int64
		var blob []byte
		if err := rows.Scan(&id, &blob); err != nil {
			return err
		}
		match(id, decodeVector(blob))
		return nil
	}, args...)
}

func (q *searchSet) reverse(ctx context.Context) error {
	return each(ctx, q.db, gen.QueryLiftWiki, func(rows *sql.Rows) error {
		var raw, wiki int64
		if err := rows.Scan(&raw, &wiki); err != nil {
			return err
		}
		q.lifts[raw] = append(q.lifts[raw], wiki)
		q.get(wiki)
		return nil
	}, q.req.SpaceId, string(definitionJSON(slices.Collect(maps.Keys(q.signals)))))
}

type indexRow struct {
	id                                                                                                   int64
	pageTitle                                                                                            string
	channel, subject, item, cursor, payload, pageID, schema, pageAttrs, quality, sourceType, sourceAttrs string
	fresh                                                                                                bool
}

func (q *searchSet) rows(ctx context.Context) error {
	lookups := subjectLookups{types: q.subjectTypes(), owners: map[string]bool{}}
	err := each(ctx, q.db, gen.QuerySearchRows, func(rows *sql.Rows) error {
		var r indexRow
		if err := rows.Scan(&r.id, &r.channel, &r.subject, &r.item, &r.cursor, &r.payload, &r.pageID, &r.schema, &r.pageAttrs, &r.quality, &r.sourceType, &r.sourceAttrs, &r.pageTitle, &r.fresh); err != nil {
			return err
		}
		return q.evaluate(r, &lookups)
	}, q.req.SpaceId, string(definitionJSON(slices.Collect(maps.Keys(q.signals)))))
	if err != nil || len(lookups.pending) == 0 {
		return err
	}
	if err = q.loadSubjects(ctx, lookups.owners); err != nil {
		return err
	}
	for _, candidate := range lookups.pending {
		if err = q.routeOriginal(candidate.row, candidate.unit, candidate.routes); err != nil {
			return err
		}
	}
	return nil
}

func (q *searchSet) evaluate(r indexRow, lookups *subjectLookups) error {
	raw := r.channel == "raw"
	if raw && !q.matchesSource(r.subject, r.sourceType) {
		return nil
	}
	if !raw && !matchesKind(q.req.NodeType, q.typed[r.schema], r.schema) {
		return nil
	}
	var unit fragment
	if err := json.Unmarshal([]byte(r.payload), &unit); err != nil {
		return err
	}
	attributes := r.pageAttrs
	if raw {
		attributes = r.sourceAttrs
	}
	fields := map[string]string{}
	if attributes != "[]" {
		if err := json.Unmarshal([]byte(attributes), &fields); err != nil {
			return err
		}
	}
	if raw {
		return q.rawHit(r, unit, fields, lookups)
	}
	if r.quality == "pending" && !q.recheckFragment(r, &unit) {
		return nil
	}
	q.stripInaccessibleLinks(r, unit, fields)
	return q.propose(r, unit, fields, q.typed[r.schema])
}

func (q *searchSet) rawHit(r indexRow, unit fragment, attrs map[string]string, lookups *subjectLookups) error {
	if attrs["@recheck"] == "true" {
		return q.propose(r, unit, map[string]string{}, nil)
	}
	routes, err := (Snapshot{Attributes: attrs}).routes()
	if err != nil || lookups.deferOriginal(r, unit, routes) {
		return nil
	}
	return q.routeOriginal(r, unit, routes)
}

func (q *searchSet) routeOriginal(r indexRow, unit fragment, routes []Snapshot) error {
	matched := false
	for _, route := range routes {
		if !route.selected(r.item) {
			continue
		}
		matched = true
		r.schema = route.Attributes["schema_id"]
		t := q.typed[r.schema]
		if !matchesKind(q.req.NodeType, t, r.schema) {
			continue
		}
		copy := *unit.Entry
		next := fragment{Title: unit.Title, Entry: &copy}
		fields, err := q.rawConditions(t, route.Attributes, r, &copy)
		if err != nil {
			if q.constrained() || q.req.Fact != nil {
				continue
			}
			// Invalid or obsolete metadata cannot erase the source text.
			// Keep the citation untyped and remove any proposed scopes.
			t, fields, copy.Scopes = nil, nil, nil
		}
		if err = q.propose(r, next, fields, t); err != nil {
			return err
		}
		if hit := q.results[r.id]; hit != nil && hit.hit.Coverage == "covered" {
			break
		}
	}
	if !matched {
		return q.propose(r, unit, map[string]string{}, nil)
	}
	return nil
}
func (q *searchSet) propose(r indexRow, unit fragment, fields map[string]string, t *blueprint) error {
	raw := r.channel == "raw"
	item := unit.Entry
	if !q.accepts(t, r.schema, fields) {
		return nil
	}
	best, coverage := q.applicable(t, item.Scopes)
	if best == nil {
		return nil
	}
	weight := 1.0
	if coverage == vocabulary.Covered && len(best.Values) > 0 {
		weight = 1.4
	}
	values := visibleValues(best)
	hit := &retrieve.SearchHit{Title: unit.Title, Snippet: item.Text, EntryId: item.Id, PageId: r.pageID,
		Subject: best.Subject, Conditions: values, Coverage: coverage.String(),
		Quality: item.Quality, Fresh: r.fresh, StepNo: item.StepNo, BlockKey: item.BlockKey,
		CitationIds: slices.Concat(item.Evidence, best.ContextEvidence), AssetIds: slices.Clone(item.MediaRefs)}
	preferImage(hit.AssetIds, q.get(r.id).closest)
	for _, group := range item.Support {
		hit.Support = append(hit.Support, &retrieve.SearchEvidenceGroup{Required: slices.Concat(group.Required, best.ContextEvidence)})
	}
	if raw && len(hit.Support) == 0 {
		// A raw paragraph depends on its own immutable anchor, plus any
		// contextual records needed to interpret its selected scope.
		hit.Support = []*retrieve.SearchEvidenceGroup{{Required: slices.Clone(hit.CitationIds)}}
	}
	if !raw {
		hit.PageKey = r.subject
	}
	if r.quality != "" && r.quality != "current" {
		hit.Quality = r.quality
	}
	q.results[r.id] = &scored{id: r.id, raw: raw, hit: hit, signals: *q.get(r.id), weight: weight, main: len(item.Evidence),
		descriptive: q.req.Fact != nil && independentSummary(item)}
	return nil
}

func preferImage(ids []string, key string) {
	if key != "" {
		if i := slices.Index(ids, key); i > 0 {
			ids[i], ids[0] = ids[0], key
		}
	}
}

func visibleValues(row *scope) map[string]string {
	values := maps.Clone(row.Values)
	for _, key := range row.Unknown {
		delete(values, key)
	}
	return values
}

func (q *searchSet) resolve(ctx context.Context) error {
	if len(q.results) == 0 {
		return nil
	}
	var ids [][2]string
	seen := map[string]bool{}
	for _, row := range q.results {
		for _, ref := range row.hit.CitationIds {
			key, _, _ := strings.Cut(ref, "#")
			if !seen[key] {
				id, cursor, _ := splitRef(ref)
				ids = append(ids, [2]string{id, cursor})
				seen[key] = true
			}
		}
	}
	return each(ctx, q.db, gen.QueryReadEvidence, func(rows *sql.Rows) error {
		s := &retrieve.ResolvedSource{}
		var latest string
		if err := rows.Scan(&s.SourceId, &s.Version, &s.Title, &s.SourceType, &s.OriginUrl, &latest); err != nil {
			return err
		}
		q.sources[s.SourceId+"@"+s.Version] = s
		q.latest[s.SourceId] = latest
		return nil
	}, q.req.SpaceId, string(definitionJSON(ids)))
}
func uniqueAppend(input []string, value string) []string {
	if slices.Contains(input, value) {
		return input
	}
	return append(input, value)
}
