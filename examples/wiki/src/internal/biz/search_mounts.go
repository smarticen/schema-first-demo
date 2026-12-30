package biz

import (
	"context"
	"database/sql"

	gen "example.com/wiki/internal/biz"
)

// A changed page cannot use its old title or combined embedding in PG.
// A surviving independently supported paragraph may still be the only
// lexical match. Offer its local body to the usual eligibility checks.
func (q *searchSet) mixedTerms(ctx context.Context, match string) error {
	if len(q.unavailable) == 0 {
		return nil
	}
	words := rankTerms(q.req.Query)
	if code := identifierTerms(q.req.Query); code != "" {
		match = identifierMatch(code)
	}
	return each(ctx, q.db, gen.QueryMatchMixedTerms, func(rows *sql.Rows) error {
		var id int64
		var body string
		if err := rows.Scan(&id, &body); err != nil {
			return err
		}
		q.get(id).text = words.rank("", body)
		return nil
	}, match, q.req.SpaceId)
}

// Multi-attachment vectors share the encoder and threshold of each
// entry. A candidate can only be promoted by its own retained mounts.
func (q *searchSet) mediaVectors(ctx context.Context) error {
	if len(q.semantic) == 0 {
		return nil
	}
	q.mountScores = map[int64]map[string]float64{}
	return each(ctx, q.db, gen.QueryMatchMediaEmbeddings, func(rows *sql.Rows) error {
		var id int64
		var ref string
		var blob []byte
		if err := rows.Scan(&id, &ref, &blob); err != nil {
			return err
		}
		score := cosine(q.semantic, decodeVector(blob))
		if score >= q.threshold {
			q.get(id)
			if q.mountScores[id] == nil {
				q.mountScores[id] = map[string]float64{}
			}
			q.mountScores[id][ref] = score
		}
		return nil
	}, q.req.SpaceId, q.model)
}

func (q *searchSet) rankMedia(row *scored) {
	scores := q.mountScores[row.id]
	if len(scores) == 0 {
		return
	}
	best := 0.0
	for _, ref := range row.hit.AssetIds {
		if scores[ref] > best {
			best = scores[ref]
			if row.visual == 0 {
				row.closest = ref
			}
		}
	}
	if best > 0 {
		row.semantic = max(row.semantic, best)
		preferImage(row.hit.AssetIds, row.closest)
	}
}
