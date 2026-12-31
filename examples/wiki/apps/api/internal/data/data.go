package data

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"time"

	"example.com/wiki/internal/conf"
	db "example.com/wiki/internal/queries"
	"example.com/wiki/internal/sqlstore"
	"github.com/go-kratos/kratos/v3/log"
	_ "github.com/jackc/pgx/v5/stdlib"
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

// Dialect identifies the database selected when opening the pool.
func (d *Data) Dialect() string { return d.dialect }

// Conn reserves one physical connection until the caller releases it.
func (d *Data) Conn(ctx context.Context) (db.Querier, func() error, error) {
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	if d.dialect == "postgres" {
		return db.NewPostgres(conn), conn.Close, nil
	}
	return db.New(conn), conn.Close, nil
}

// Q returns sqlc Queries bound to the active context transaction if present.
func (d *Data) Q(ctx context.Context) db.Querier {
	if tx, ok := sqlstore.Tx(ctx, d.db); ok {
		if d.dialect == "postgres" {
			return db.NewPostgres(tx)
		}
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

// Size the pool per process against the database's connection budget.
func configurePool(conn *sql.DB) error {
	const key = "WIKI_DB_POOL_SIZE"
	maxOpen := 16
	if s := os.Getenv(key); s != "" {
		// Accept only positive decimal values representable by Go and Node.
		n, err := strconv.ParseUint(s, 10, min(53, strconv.IntSize-1))
		if err != nil || n == 0 {
			return fmt.Errorf("%s must be a positive integer", key)
		}
		maxOpen = int(n)
	}
	if maxOpen < 2 {
		return fmt.Errorf("%s must be at least 2", key)
	}
	conn.SetMaxOpenConns(maxOpen)
	conn.SetMaxIdleConns(min(8, maxOpen))
	conn.SetConnMaxLifetime(3 * time.Minute)
	conn.SetConnMaxIdleTime(time.Minute)
	return nil
}

// NewData opens the SQL database and returns a cleanup func.
func NewData(c *conf.Data) (*Data, func(), error) {
	dc := c.GetDatabase()
	driver := dc.GetDriver()
	source := dc.GetSource()
	switch driver {
	case "", "sqlite":
		driver = "sqlite"
	case "postgres", "pgx":
		driver = "pgx"
	default:
		return nil, nil, fmt.Errorf("unsupported database driver %q", driver)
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
	} else if err := configurePool(conn); err != nil {
		_ = conn.Close()
		return nil, nil, err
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
	queries := db.New(conn)
	if driver == "pgx" {
		driver = "postgres"
		queries = db.NewPostgres(conn)
	}
	return &Data{
		db:      conn,
		queries: queries,
		dialect: driver,
	}, cleanup, nil
}
