package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"example.com/wiki/app/internal/criteria"
	"example.com/wiki/app/internal/vocabulary"
	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
	queries "example.com/wiki/internal/queries"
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
	if db != nil && db.Dialect() == "postgres" {
		q.mode = "postgresql"
	}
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
	if match == "" {
		return nil
	}
	words := rankTerms(q.req.Query)
	db := q.db.Q(ctx)
	if code := identifierTerms(q.req.Query); code != "" {
		return readRows(db.MatchIdentifier(ctx, queries.MatchIdentifierParams{
			SearchLex:    identifierMatch(code),
			SpaceID:      q.req.SpaceId,
			TitleCode:    code,
			FragmentCode: code,
		})).each(func(row queries.MatchIdentifierRow) error {
			q.get(row.ID).text = words.rank(row.Title, row.Fragment)
			return nil
		})
	}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchTerms(ctx, db, match)).each(func(row queries.MatchTermsRow) error {
		q.get(row.ID).text = words.rank(row.Title, row.Fragment)
		return nil
	})
}

func (q *searchSet) vectors(ctx context.Context) error {
	if len(q.queryImage) > 0 {
		q.mode += "+image-similarity"
		err := readRows(q.db.Q(ctx).MatchImages(ctx, q.req.SpaceId)).each(func(row queries.MatchImagesRow) error {
			id, v := row.ID, decodeVector(row.Visual)

			if score := Similarity(q.queryImage, v); score >= 0.82 {
				q.get(id).visual = score
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(q.queryImage) > 0 {
		if err := q.moreImages(ctx); err != nil {
			return err
		}
	}
	if len(q.semantic) == 0 {
		return nil
	}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchEmbeddings(ctx, q.db.Q(ctx), q.model)).each(func(row queries.MatchEmbeddingsRow) error {
		id, v := row.ID, decodeVector(row.Embedding)

		if score := cosine(q.semantic, v); score >= q.threshold {
			q.get(id).semantic = score
		}
		return nil
	})
}
func (q *searchSet) moreImages(ctx context.Context) error {
	return readRows(q.db.Q(ctx).MoreVisuals(ctx, q.req.SpaceId)).each(func(record queries.MoreVisualsRow) error {
		var id int64
		var key string
		var blob []byte
		id, key, blob = record.ID, record.AssetRef, record.Visual
		if score := Similarity(q.queryImage, decodeVector(blob)); score >= 0.82 && score > q.get(id).visual {
			q.get(id).visual = score
			q.get(id).closest = key
		}
		return nil
	})
}

func (q *searchSet) reverse(ctx context.Context) error {
	return readRows(ops.SpaceID(q.req.SpaceId).LiftWiki(ctx, q.db.Q(ctx), string(definitionJSON(slices.Collect(maps.Keys(q.signals)))))).each(func(record queries.LiftWikiRow) error {
		q.lifts[record.ID] = append(q.lifts[record.ID], record.ID_2)
		q.get(record.ID_2)
		return nil
	})
}

type indexRow struct {
	id                                                                                                   int64
	pageTitle                                                                                            string
	channel, subject, item, cursor, payload, pageID, schema, pageAttrs, quality, sourceType, sourceAttrs string
	fresh                                                                                                bool
}

func (q *searchSet) rows(ctx context.Context) error {
	lookups := subjectLookups{types: q.subjectTypes(), owners: map[string]bool{}}
	err := readRows(ops.SpaceID(q.req.SpaceId).SearchRows(ctx, q.db.Q(ctx), string(definitionJSON(slices.Collect(maps.Keys(q.signals)))))).each(func(record queries.SearchRowsRow) error {
		var r indexRow
		r.id = record.ID
		r.channel = record.Channel
		r.subject = record.Subject
		r.item = record.Item
		r.cursor = record.Cursor
		r.payload = record.Payload
		r.pageID = record.ID_2
		r.schema = record.SchemaID
		r.pageAttrs = record.Attributes
		r.quality = record.Quality
		r.sourceType = record.SourceType
		r.sourceAttrs = record.Attributes_2
		r.pageTitle = record.Title
		r.fresh = record.Unpublished
		return q.evaluate(r, &lookups)
	})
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
	return readRows(ops.SpaceID(q.req.SpaceId).ReadEvidence(ctx, q.db.Q(ctx), string(definitionJSON(ids)))).each(func(record queries.ReadEvidenceRow) error {
		s := &retrieve.ResolvedSource{}
		var latest string
		s.SourceId = record.SourceID
		s.Version = record.Cursor
		s.Title = record.Name
		s.SourceType = record.SourceType
		s.OriginUrl = record.Origin
		latest = record.SyncCursor
		q.sources[s.SourceId+"@"+s.Version] = s
		q.latest[s.SourceId] = latest
		return nil
	})
}
func uniqueAppend(input []string, value string) []string {
	if slices.Contains(input, value) {
		return input
	}
	return append(input, value)
}
