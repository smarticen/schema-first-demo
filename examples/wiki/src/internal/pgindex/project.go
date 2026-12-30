// Package pgindex maintains a disposable, snapshot-bound candidate index.
// It never returns text, documents, claims, permissions or media.
package pgindex

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrChanged means the caller must use a fresh source snapshot.
var ErrChanged = errors.New("retrieval snapshot changed")

type Cut struct {
	Space, Snapshot, Model string
}

// Stamp changes whenever a chunk's content or embedding changes. Numeric
// row ids alone do not suffice after a restore or an in-place re-embedding.
type Row struct {
	ID                          int64
	Stamp, Channel, Title, Text string
	Embedding                   []float32
}

type Source interface {
	Current(ctx context.Context, space string) (string, error)
	Keys(ctx context.Context, space string) (map[int64]string, error)
	Read(ctx context.Context, cut Cut, ids []int64) ([]Row, error)
}

type Index struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*Index, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	}
	cfg.MaxConns = min(4, cfg.MaxConns)
	cfg.MinConns = min(cfg.MaxConns, cfg.MinConns)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Index{pool: pool}, nil
}

func (idx *Index) Close() { idx.pool.Close() }

const loadHead = `SELECT snapshot,model FROM wiki_search.heads WHERE space_id=$1`

// Sync serializes writers for one space. Readers see either the previous
// complete cut or its replacement. No PostgreSQL operation is performed
// while holding a SQLite transaction or a SQLite result set.
func (idx *Index) Sync(ctx context.Context, cut Cut, source Source) error {
	return pgx.BeginFunc(ctx, idx.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO wiki_search.heads(space_id,snapshot,model)
            VALUES ($1,'','') ON CONFLICT DO NOTHING`, cut.Space); err != nil {
			return err
		}
		var snapshot, model string
		if err := tx.QueryRow(ctx, loadHead+" FOR UPDATE", cut.Space).Scan(&snapshot, &model); err != nil {
			return err
		}
		if snapshot == cut.Snapshot && model == cut.Model {
			return nil
		}
		if err := refresh(ctx, tx, cut, source, model != cut.Model); err != nil {
			return err
		}
		now, err := source.Current(ctx, cut.Space)
		if err != nil {
			return err
		}
		if now != cut.Snapshot {
			return ErrChanged
		}
		_, err = tx.Exec(ctx, `UPDATE wiki_search.heads SET snapshot=$2,model=$3 WHERE space_id=$1`,
			cut.Space, cut.Snapshot, cut.Model)
		return err
	})
}

func refresh(ctx context.Context, tx pgx.Tx, cut Cut, source Source, reset bool) error {
	keys, err := source.Keys(ctx, cut.Space)
	if err != nil {
		return err
	}
	if err = prune(ctx, tx, cut.Space, keys, reset); err != nil {
		return err
	}
	ids := make([]int64, 0, len(keys))
	for id := range keys {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for group := range slices.Chunk(ids, 128) {
		documents, err := source.Read(ctx, cut, group)
		if err != nil {
			return err
		}
		if err = stage(ctx, tx, cut.Space, group, keys, documents); err != nil {
			return err
		}
	}
	return nil
}

// Remove absent rows and skip unchanged ones. On a model change every row
// must be staged again even when text is unchanged.
func prune(ctx context.Context, tx pgx.Tx, space string, keys map[int64]string, reset bool) error {
	rows, err := tx.Query(ctx, `SELECT chunk_id,stamp FROM wiki_search.fragments WHERE space_id=$1`, space)
	if err != nil {
		return err
	}
	var id int64
	var stamp string
	var removed []int64
	_, err = pgx.ForEachRow(rows, []any{&id, &stamp}, func() error {
		if want, ok := keys[id]; !ok {
			removed = append(removed, id)
		} else if !reset && want == stamp {
			delete(keys, id)
		}
		return nil
	})
	if err != nil || len(removed) == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM wiki_search.fragments WHERE space_id=$1 AND chunk_id=ANY($2::bigint[])`, space, removed)
	return err
}

const saveRow = `INSERT INTO wiki_search.fragments(space_id,chunk_id,stamp,channel,terms,embedding)
    VALUES($1,$2,$3,$4,setweight(to_tsvector('simple',$5),'A') || setweight(to_tsvector('simple',$6),'B'),
        $7::real[]::vector)
    ON CONFLICT(space_id,chunk_id) DO UPDATE SET stamp=excluded.stamp,channel=excluded.channel,
        terms=excluded.terms,embedding=excluded.embedding`

func stage(ctx context.Context, tx pgx.Tx, space string, ids []int64, keys map[int64]string, documents []Row) error {
	if len(ids) != len(documents) {
		return ErrChanged
	}
	batch := &pgx.Batch{}
	for i, row := range documents {
		if row.ID != ids[i] || row.Stamp == "" || row.Stamp != keys[row.ID] {
			return ErrChanged
		}
		batch.Queue(saveRow, space, row.ID, row.Stamp, row.Channel, row.Title, row.Text, row.Embedding)
	}
	return tx.SendBatch(ctx, batch).Close()
}
