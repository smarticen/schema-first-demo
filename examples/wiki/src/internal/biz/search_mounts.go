package biz

import (
	"context"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
)

// Multi-attachment vectors share the encoder and threshold of each
// entry. A candidate can only be promoted by its own retained mounts.
func (q *searchSet) mediaVectors(ctx context.Context) error {
	if len(q.semantic) == 0 {
		return nil
	}
	q.mountScores = map[int64]map[string]float64{}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchMediaEmbeddings(ctx, q.db.Q(ctx), q.model)).each(func(record queries.MatchMediaEmbeddingsRow) error {
		var id int64
		var ref string
		var blob []byte
		id, ref, blob = record.ChunkID, record.AssetRef, record.Embedding
		score := cosine(q.semantic, decodeVector(blob))
		if score >= q.threshold {
			q.get(id)
			if q.mountScores[id] == nil {
				q.mountScores[id] = map[string]float64{}
			}
			q.mountScores[id][ref] = score
		}
		return nil
	})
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
