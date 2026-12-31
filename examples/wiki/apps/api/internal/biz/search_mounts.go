package biz

import (
	"context"

	"github.com/samber/lo"

	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

// Multi-attachment vectors share the encoder and threshold of each
// entry. A candidate can only be promoted by its own retained mounts.
func (q *searchSet) mediaVectors(ctx context.Context) error {
	if len(q.semantic) == 0 {
		return nil
	}
	q.mountScores = map[int64]map[string]float64{}
	return readRows(ops.SpaceID(q.req.SpaceId).MatchMediaEmbeddings(ctx, q.db.Q(ctx), q.model)).visit(func(row queries.MatchMediaEmbeddingsRow) {
		if score := cosine(q.semantic, decodeVector(row.Embedding)); score >= q.threshold {
			id := row.ChunkID
			q.get(id)
			if q.mountScores[id] == nil {
				q.mountScores[id] = map[string]float64{}
			}
			q.mountScores[id][row.AssetRef] = score
		}
	})
}

func (q *searchSet) rankMedia(row *scored) {
	scores := q.mountScores[row.id]
	if len(scores) == 0 || len(row.hit.AssetIds) == 0 {
		return
	}
	ref := lo.MaxBy(row.hit.AssetIds, func(a, b string) bool { return scores[a] > scores[b] })
	if best := scores[ref]; best > 0 {
		if row.visual == 0 {
			row.closest = ref
		}
		row.semantic = max(row.semantic, best)
		preferImage(row.hit.AssetIds, row.closest)
	}
}
