package biz

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.com/wiki/app/internal/pgindex"
	gen "example.com/wiki/internal/biz"
)

type projectionSource struct {
	db gen.Statements
}

func (s projectionSource) Current(ctx context.Context, space string) (string, error) {
	var token string
	err := s.db.One(ctx, gen.QueryIndexEpoch, space).Scan(&token)
	return token, err
}

func (s projectionSource) Keys(ctx context.Context, space string) (map[int64]string, error) {
	keys := map[int64]string{}
	err := each(ctx, s.db, gen.QueryIndexKeys, func(rows *sql.Rows) error {
		var id int64
		var stamp string
		if err := rows.Scan(&id, &stamp); err != nil {
			return err
		}
		keys[id] = stamp
		return nil
	}, space)
	return keys, err
}

func (s projectionSource) Read(ctx context.Context, cut pgindex.Cut, ids []int64) ([]pgindex.Row, error) {
	result := make([]pgindex.Row, 0, len(ids))
	err := each(ctx, s.db, gen.QueryIndexBatch, func(rows *sql.Rows) error {
		var row pgindex.Row
		var data []byte
		if err := rows.Scan(&row.ID, &row.Stamp, &row.Channel, &row.Title, &row.Text, &data); err != nil {
			return err
		}
		row.Embedding = floatVector(decodeVector(data))
		result = append(result, row)
		return nil
	}, cut.Model, cut.Space, string(definitionJSON(ids)))
	return result, err
}

func floatVector(values []float64) []float32 {
	if len(values) == 0 {
		return nil
	}
	result := make([]float32, len(values))
	for i, v := range values {
		result[i] = float32(v)
	}
	return result
}

type projectionResult struct {
	token  string
	scores []pgindex.Signal
}

func (q *searchSet) factOnly() bool {
	return q.req.Fact != nil && strings.TrimSpace(q.req.Query) == "" && q.req.ImageData == "" && q.req.ImageAssetId == ""
}

// Perform slow external work outside the read/authorization transaction.
// No proposed scores are consumed until the local cut is checked again.
func (work *Workspace) prepareQuery(ctx context.Context, q *searchSet) error {
	if q.factOnly() {
		q.mode = "fact"
		return nil
	}
	if err := work.prepareEmbedding(ctx, q); err != nil {
		return err
	}
	worker := work.indexer
	if worker == nil || !worker.usePG {
		return nil
	}
	if worker.pg == nil {
		q.mode += "+pg-offline"
		return nil
	}
	source := projectionSource{work.store}
	snapshot, err := source.Current(ctx, q.req.SpaceId)
	if err != nil {
		return err
	}
	cut := pgindex.Cut{Space: q.req.SpaceId, Snapshot: snapshot, Model: worker.model()}
	if len(q.semantic) > 0 && cut.Model != q.model {
		q.mode += "+pg-model-changed"
		return nil
	}
	words := queryWords(q.req.Query)
	for _, suffix := range identifierSuffixes(q.req.Query) {
		words = append(words, suffix+":*")
	}
	probe := pgindex.Query{Terms: strings.Join(words, " | "), Vector: floatVector(q.semantic), Threshold: q.threshold}
	prepared, err := worker.query(ctx, source, cut, probe, identifierTerms(q.req.Query))
	if err != nil {
		if errors.Is(err, pgindex.ErrChanged) {
			q.mode += "+pg-stale"
		} else {
			q.mode += "+pg-offline"
		}
		return ctx.Err()
	}
	q.projected = prepared
	return nil
}

// For a selective identifier, bound the lexical PG branch by the same
// necessary word sequence used on SQLite. If the set is large, let PG
// run its normal query and validate all returned candidates locally.
// Never truncate an eligibility set, or constrain the vector branch.
func (s projectionSource) identifierIDs(ctx context.Context, space, code string) ([]int64, error) {
	rows, err := s.db.Many(ctx, gen.QueryMatchIdentifier, identifierMatch(code), space, code, code)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := []int64{}
	for rows.Next() {
		if len(ids) == 1024 {
			return nil, nil
		}
		var id int64
		var title, body string
		if err := rows.Scan(&id, &title, &body); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (w *indexWorker) query(ctx context.Context, source projectionSource, cut pgindex.Cut, probe pgindex.Query, code string) (*projectionResult, error) {
	ctx, cancel := context.WithTimeout(ctx, retrievalTimeout("WIKI_PG_QUERY_TIMEOUT", 2*time.Second))
	defer cancel()
	if code != "" {
		ids, err := source.identifierIDs(ctx, cut.Space, code)
		if err != nil {
			return nil, err
		}
		probe.LexicalIDs = ids
	}
	scores, err := w.pg.Candidates(ctx, cut, probe)
	if errors.Is(err, pgindex.ErrChanged) {
		// Catch up a recently committed revision without waiting for the
		// background worker. A slow or superseded sync uses local FTS.
		if err = w.pg.Sync(ctx, cut, source); err != nil {
			return nil, err
		}
		scores, err = w.pg.Candidates(ctx, cut, probe)
	}
	if err != nil {
		return nil, err
	}
	return &projectionResult{cut.Snapshot, scores}, nil
}

func (q *searchSet) useProjection(ctx context.Context) (bool, error) {
	if q.projected == nil {
		return false, nil
	}
	snapshot, err := (projectionSource{q.db}).Current(ctx, q.req.SpaceId)
	if err != nil {
		return false, err
	}
	if snapshot != q.projected.token {
		q.projected = nil
		q.mode += "+pg-stale"
		return false, nil
	}
	keep, err := q.projectedCodes(ctx)
	if err != nil {
		return false, err
	}
	for _, row := range q.projected.scores {
		if keep != nil && row.Text > 0 && !keep[row.ID] {
			if row.Semantic <= 0 {
				continue
			}
			row.Text = 0
		}
		signal := q.get(row.ID)
		signal.text = max(signal.text, row.Text)
		signal.semantic = max(signal.semantic, row.Semantic)
	}
	q.mode = strings.Replace(q.mode, "fts5", "postgresql", 1)
	if len(q.semantic) > 0 {
		q.mode += "+pgvector"
	}
	return true, nil
}

// The PG index retains lexemes only. Check the exact sequence on the
// current local cut before expanding reverse links or hydrating candidates.
func (q *searchSet) projectedCodes(ctx context.Context) (map[int64]bool, error) {
	code := identifierTerms(q.req.Query)
	if code == "" {
		return nil, nil
	}
	var ids []int64
	for _, row := range q.projected.scores {
		if row.Text > 0 {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	keep := map[int64]bool{}
	err := each(ctx, q.db, gen.QueryProjectedIdentifier, func(rows *sql.Rows) error {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		keep[id] = true
		return nil
	}, string(definitionJSON(ids)), q.req.SpaceId, code, code)
	return keep, err
}
