package domain

import (
	"context"
)

// Transaction executes fn inside a database transaction propagated via context.
type Transaction interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}
