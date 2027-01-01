package domain

import (
	"context"
	"errors"

	"example.com/wiki/internal/workers"
)

// RegisterAuditWriter binds an in-process append to its declared input.
// The caller decides whether a failed acknowledgement aborts its transaction.
func RegisterAuditWriter(rt *workers.Runtime, write func(context.Context, *AuditCommand) error) func(context.Context, *AuditCommand) error {
	send := workers.RegisterWriter(rt, workers.Supervisor(5, 60), 64, write)
	return func(ctx context.Context, cmd *AuditCommand) error {
		if cmd == nil {
			return errors.New("nil audit command")
		}
		return send(ctx, cmd)
	}
}
