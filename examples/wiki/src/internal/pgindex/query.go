package pgindex

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
)

// Query contains the tokenizer's OR expression (words or prefixes) and an
// optional vector from exactly Cut.Model. It is transient and is not logged.
type Query struct {
	Terms     string
	Vector    []float32
	Threshold float64
	// Nil leaves lexical retrieval unrestricted. A non-nil set is
	// complete for this snapshot, including the empty set.
	LexicalIDs []int64
}

type Signal struct {
	ID             int64
	Text, Semantic float64
}

// The two channels have independent snapshot transactions. Matching the
// token and model in each transaction prevents a concurrent switchover from
// producing a mixed ranking. A failed branch discards the entire proposal.
func (idx *Index) Candidates(ctx context.Context, cut Cut, q Query) ([]Signal, error) {
	tasks, ctx := errgroup.WithContext(ctx)
	var results [2][]Signal
	for i, channel := range []string{"wiki", "raw"} {
		tasks.Go(func() error {
			var err error
			results[i], err = idx.branch(ctx, cut, channel, q)
			return err
		})
	}
	if err := tasks.Wait(); err != nil {
		return nil, err
	}
	return append(results[0], results[1]...), nil
}

// PostgreSQL FTS uses simple lexemes supplied by the same tokenizer as
// SQLite. Exact pgvector cosine retrieval avoids truncating the pool before
// scope and citation checks. GIN and vector similarity remain separate
// signals, combined only by the application's per-channel RRF.
const lexicalCandidates = `
    SELECT chunk_id,ts_rank_cd(terms,to_tsquery('simple',NULLIF($3,'')),32)::float8,0::float8
    FROM wiki_search.fragments
    WHERE space_id=$1 AND channel=$2 AND terms @@ to_tsquery('simple',NULLIF($3,''))`

const vectorCandidates = `
    UNION ALL
    SELECT chunk_id,0::float8,1 - (embedding <=> $4::real[]::vector)
    FROM wiki_search.fragments
    WHERE space_id=$1 AND channel=$2
    AND CASE WHEN vector_dims(embedding)=$5 THEN 1 - (embedding <=> $4::real[]::vector)>=$6 ELSE false END`

func (idx *Index) branch(ctx context.Context, cut Cut, channel string, q Query) ([]Signal, error) {
	var result []Signal
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, idx.pool, opts, func(tx pgx.Tx) error {
		var snapshot, model string
		err := tx.QueryRow(ctx, loadHead, cut.Space).Scan(&snapshot, &model)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrChanged
		}
		if err != nil {
			return err
		}
		if snapshot != cut.Snapshot || model != cut.Model {
			return ErrChanged
		}
		lexical := lexicalCandidates
		args := []any{cut.Space, channel, q.Terms, q.Vector, len(q.Vector), q.Threshold}
		if q.LexicalIDs != nil {
			lexical += " AND chunk_id=ANY($7::bigint[])"
			args = append(args, q.LexicalIDs)
		}
		rows, err := tx.Query(ctx, lexical+vectorCandidates, args...)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Signal])
		return err
	})
	return result, err
}
