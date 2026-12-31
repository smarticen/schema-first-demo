package biz

import (
	"context"
	"encoding/json"
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"
	"github.com/samber/lo/it"

	"example.com/wiki/internal/domain"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/criteria"
	"example.com/wiki/internal/vocabulary"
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
	validateImage   func(context.Context) error
	req             *retrieve.SearchKnowledgeRequest
	db              domain.Statements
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

func newSearch(db domain.Statements, req *retrieve.SearchKnowledgeRequest) (*searchSet, error) {
	q := &searchSet{req: req, db: db, results: map[int64]*scored{}, signals: map[int64]*signals{},
		aliases: map[string][]string{}, entities: map[string]*subjectValues{}, latest: map[string]string{}, sources: map[string]*retrieve.ResolvedSource{}, lifts: map[int64][]int64{}, mode: "fts5"}
	if db != nil && db.Dialect() == "postgres" {
		q.mode = "postgresql"
	}
	if len([]rune(req.Query)) > 512 || (req.ImageAssetId != "" && req.ImageData != "") {
		return nil, domain.ErrWikiPageInvalidArgument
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
	if signal := q.signals[id]; signal != nil {
		return signal
	}
	signal := &signals{}
	q.signals[id] = signal
	return signal
}

func (q *searchSet) retrieve(ctx context.Context, work *Workspace) error {
	for _, step := range []func(context.Context) error{q.sourceSelection, q.validateImage, q.text, q.vectors, q.mediaVectors} {
		if step == nil { // Only queries referencing a stored image require revalidation.
			continue
		}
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
	match := terms(q.req.Query, true)
	if match == "" {
		if len(q.queryImage) == 0 && q.req.Fact == nil {
			return domain.ErrWikiPageInvalidArgument
		}
		return nil
	}
	words := rankTerms(q.req.Query)
	db := q.db.Q(ctx)
	score := func(row queries.MatchTermsRow) { q.get(row.ID).text = words.rank(row.Title, row.Fragment) }
	if code := identifierTerms(q.req.Query); code != "" {
		query := ops.SpaceID(q.req.SpaceId).SearchLex(identifierMatch(code))
		return readRows(query.MatchIdentifier(ctx, db, code)).visit(func(row queries.MatchIdentifierRow) { score(queries.MatchTermsRow(row)) })
	}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchTerms(ctx, db, match)).visit(score)
}

func (q *searchSet) vectors(ctx context.Context) error {
	if len(q.queryImage) > 0 {
		q.mode += "+image-similarity"
		db, space := q.db.Q(ctx), q.req.SpaceId
		if err := readRows(db.MatchImages(ctx, space)).visit(func(r queries.MatchImagesRow) {
			q.visual(r.ID, "", r.Visual)
		}); err != nil {
			return err
		}
		if err := readRows(db.MoreVisuals(ctx, space)).visit(func(r queries.MoreVisualsRow) {
			q.visual(r.ID, r.AssetRef, r.Visual)
		}); err != nil {
			return err
		}
	}
	if len(q.semantic) == 0 {
		return nil
	}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchEmbeddings(ctx, q.db.Q(ctx), q.model)).visit(func(row queries.MatchEmbeddingsRow) {
		if score := cosine(q.semantic, decodeVector(row.Embedding)); score >= q.threshold {
			q.get(row.ID).semantic = score
		}
	})
}

func (q *searchSet) visual(id int64, ref string, blob []byte) {
	if score := Similarity(q.queryImage, decodeVector(blob)); score >= 0.82 {
		if hit := q.get(id); score > hit.visual {
			hit.visual, hit.closest = score, ref
		}
	}
}

func (q *searchSet) reverse(ctx context.Context) error {
	return readRows(ops.SpaceID(q.req.SpaceId).LiftWiki(ctx, q.db.Q(ctx), definitionText(lo.Keys(q.signals)))).visit(func(record queries.LiftWikiRow) {
		q.lifts[record.ID] = append(q.lifts[record.ID], record.ID_2)
		q.get(record.ID_2)
	})
}

type indexRow = queries.SearchRowsRow

func (q *searchSet) rows(ctx context.Context) error {
	lookups := subjectLookups{types: q.subjectTypes(), owners: map[string]bool{}}
	err := readRows(ops.SpaceID(q.req.SpaceId).SearchRows(ctx, q.db.Q(ctx), definitionText(lo.Keys(q.signals)))).each(func(record queries.SearchRowsRow) error {
		return q.evaluate(record, &lookups)
	})
	if err != nil || len(lookups.pending) == 0 {
		return err
	}
	if err = q.loadSubjects(ctx, lookups.owners); err != nil {
		return err
	}
	for _, candidate := range lookups.pending {
		q.routeOriginal(candidate.row, candidate.unit, candidate.routes)
	}
	return nil
}

func (q *searchSet) evaluate(r indexRow, lookups *subjectLookups) error {
	raw := r.Channel == "raw"
	if raw && !q.matchesSource(r.Subject, r.SourceType) {
		return nil
	}
	if !raw && !matchesKind(q.req.NodeType, q.typed[r.SchemaID], r.SchemaID) {
		return nil
	}
	var unit fragment
	if err := json.Unmarshal([]byte(r.Payload), &unit); err != nil {
		return err
	}
	attributes := lo.Ternary(raw, r.SourceAttributes, r.PageAttributes)
	fields := map[string]string{}
	if attributes != "[]" {
		if err := json.Unmarshal([]byte(attributes), &fields); err != nil {
			return err
		}
	}
	if raw {
		q.rawHit(r, unit, fields, lookups)
	} else if r.Quality != "pending" || q.recheckFragment(r, &unit) {
		q.stripInaccessibleLinks(r, unit, fields)
		q.propose(r, unit, fields, q.typed[r.SchemaID])
	}
	return nil
}

func (q *searchSet) rawHit(r indexRow, unit fragment, attrs map[string]string, lookups *subjectLookups) {
	if attrs["@recheck"] == "true" {
		q.propose(r, unit, map[string]string{}, nil)
		return
	}
	routes, err := (Snapshot{Attributes: attrs}).routes()
	if err == nil && !lookups.deferOriginal(r, unit, routes) {
		q.routeOriginal(r, unit, routes)
	}
}

func (q *searchSet) routeOriginal(r indexRow, unit fragment, routes []Snapshot) {
	matched := false
	for _, route := range routes {
		if !route.selected(r.Item) {
			continue
		}
		matched = true
		r.SchemaID = route.Attributes["schema_id"]
		t := q.typed[r.SchemaID]
		if !matchesKind(q.req.NodeType, t, r.SchemaID) {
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
		q.propose(r, next, fields, t)
		if hit := q.results[r.ID]; hit != nil && hit.hit.Coverage == "covered" {
			break
		}
	}
	if !matched {
		q.propose(r, unit, map[string]string{}, nil)
	}
}
func (q *searchSet) propose(r indexRow, unit fragment, fields map[string]string, t *blueprint) {
	raw := r.Channel == "raw"
	item := unit.Entry
	if !q.accepts(t, r.SchemaID, fields) {
		return
	}
	best, coverage := q.applicable(t, item.Scopes)
	if best == nil {
		return
	}
	weight := lo.Ternary(coverage == vocabulary.Covered && len(best.Values) > 0, 1.4, 1.0)
	signal := q.get(r.ID)
	quality := lo.Ternary(r.Quality == "" || r.Quality == "current", item.Quality, r.Quality)
	hit := &retrieve.SearchHit{Title: unit.Title, Snippet: item.Text, EntryId: item.Id, PageId: r.PageID,
		PageKey: lo.Ternary(raw, "", r.Subject), Subject: best.Subject, Conditions: visibleValues(best), Coverage: coverage.String(),
		Quality: quality, Fresh: r.Unpublished, StepNo: item.StepNo, BlockKey: item.BlockKey,
		CitationIds: slices.Concat(item.Evidence, best.ContextEvidence), AssetIds: slices.Clone(item.MediaRefs)}
	preferImage(hit.AssetIds, signal.closest)
	for _, group := range item.Support {
		hit.Support = append(hit.Support, &retrieve.SearchEvidenceGroup{Required: slices.Concat(group.Required, best.ContextEvidence)})
	}
	if raw && len(hit.Support) == 0 {
		// A raw paragraph depends on its own immutable anchor, plus any
		// contextual records needed to interpret its selected scope.
		hit.Support = []*retrieve.SearchEvidenceGroup{{Required: slices.Clone(hit.CitationIds)}}
	}
	q.results[r.ID] = &scored{id: r.ID, raw: raw, hit: hit, signals: *signal, weight: weight, main: len(item.Evidence),
		descriptive: q.req.Fact != nil && independentSummary(item)}
}

// Use the first available image in the caller's preference order.
func preferImage(ids []string, keys ...string) {
	for _, key := range keys {
		if key == "" {
			continue
		}
		if i := slices.Index(ids, key); i >= 0 {
			ids[i], ids[0] = ids[0], key
			return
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
	refs := it.FlatMap(maps.Values(q.results), func(r *scored) iter.Seq[string] { return slices.Values(r.hit.CitationIds) })
	ids := it.UniqMap(refs, func(ref string) [2]string {
		id, cursor, _ := splitRef(ref)
		return [2]string{id, cursor}
	})
	return readRows(ops.SpaceID(q.req.SpaceId).ReadEvidence(ctx, q.db.Q(ctx), definitionText(slices.Collect(ids)))).visit(func(r queries.ReadEvidenceRow) {
		q.sources[r.SourceID+"@"+r.Cursor] = &retrieve.ResolvedSource{
			SourceId: r.SourceID, Version: r.Cursor, Title: r.Name, SourceType: r.SourceType, OriginUrl: r.Origin,
		}
		q.latest[r.SourceID] = r.SyncCursor
	})
}
func uniqueAppend(input []string, value string) []string {
	if slices.Contains(input, value) {
		return input
	}
	return append(input, value)
}
