package data

import (
	"context"
	"database/sql"

	"example.com/todo/internal/conf"
	"example.com/todo/internal/data/db"
	"example.com/todo/internal/sqlstore"
	"github.com/go-kratos/kratos/v3/log"
	_ "modernc.org/sqlite"
)

// Data holds the long-lived database pool and sqlc Queries shared by repos.
type Data struct {
	db      *sql.DB
	queries *db.Queries
	dialect string
}

func (d *Data) InTx(ctx context.Context, fn func(context.Context) error) error {
	return sqlstore.InTx(ctx, d.db, fn)
}

// Q returns sqlc Queries bound to the active context transaction if present.
func (d *Data) Q(ctx context.Context) *db.Queries {
	if tx, ok := sqlstore.Tx(ctx, d.db); ok {
		return d.queries.WithTx(tx)
	}
	return d.queries
}

// QueryContext executes a query on the active context transaction if present, otherwise on the pool.
func (d *Data) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if tx, ok := sqlstore.Tx(ctx, d.db); ok {
		return tx.QueryContext(ctx, query, args...)
	}
	return d.db.QueryContext(ctx, query, args...)
}

// NewData opens the SQL database and returns a cleanup func.
func NewData(c *conf.Data) (*Data, func(), error) {
	dc := c.GetDatabase()
	driver := dc.GetDriver()
	source := dc.GetSource()
	if driver == "" {
		driver = "sqlite"
	}
	if driver == "sqlite" {
		var err error
		source, err = sqlstore.SQLiteSource(source)
		if err != nil {
			return nil, nil, err
		}
	}
	conn, err := sql.Open(driver, source)
	if err != nil {
		return nil, nil, err
	}
	if driver == "sqlite" {
		conn.SetMaxOpenConns(1)
	}
	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	cleanup := func() {
		log.Info("closing the data resources")
		if err := conn.Close(); err != nil {
			log.Error("failed closing the database", "err", err)
		}
	}

	return &Data{
		db:      conn,
		queries: db.New(conn),
		dialect: driver,
	}, cleanup, nil
}
