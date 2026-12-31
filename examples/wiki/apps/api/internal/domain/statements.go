package domain

import (
	"context"

	"example.com/wiki/internal/queries"
)

type Statements interface {
	Transaction
	Q(context.Context) db.Querier
	Dialect() string
	Conn(context.Context) (db.Querier, func() error, error)
}
