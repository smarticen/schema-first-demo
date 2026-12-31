package sqlstore

import (
	"context"
	"database/sql"
)

type txKey struct{ db *sql.DB }

func Tx(ctx context.Context, db *sql.DB) (*sql.Tx, bool) {
	tx, ok := ctx.Value(txKey{db}).(*sql.Tx)
	return tx, ok
}

// InTx executes fn inside a SQL transaction bound to ctx.
func InTx(ctx context.Context, db *sql.DB, fn func(ctx context.Context) error) error {
	if _, ok := Tx(ctx, db); ok {
		return fn(ctx)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Also release the connection on panic. Rollback is harmless after Commit.
	defer func() { _ = tx.Rollback() }()
	txCtx := context.WithValue(ctx, txKey{db}, tx)
	if err := fn(txCtx); err != nil {
		return err
	}
	return tx.Commit()
}
