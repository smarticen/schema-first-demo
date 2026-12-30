package biz

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	queries "example.com/wiki/internal/queries"
	"github.com/robfig/cron/v3"
	"golang.org/x/sync/errgroup"
)

// The worker budget is independent of HTTP waiters and individual parser
// deadlines. It is renewed only when the next job starts.
func refreshBudget() time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("WIKI_REFRESH_TIMEOUT")))
	if err != nil || d <= 0 {
		return 5 * time.Minute
	}
	return d
}

// Collect due IDs and release the SQL cursor before submitting any jobs.
// The SQLite store may have a single connection. An open cursor would
// block every compiler worker from reading the first source.
func (work *Workspace) dueSpaces(ctx context.Context, now time.Time) ([]string, error) {
	minute := now.Truncate(time.Minute)
	var due []string
	err := readRows(work.store.Q(ctx).ScheduledSpaces(ctx)).each(func(record queries.ScheduledSpacesRow) error {
		rule, err := cron.ParseStandard(record.RefreshSchedule)
		if err == nil && rule.Next(minute.Add(-time.Minute)).Equal(minute) {
			due = append(due, record.ID)
		}
		return nil
	})
	return due, err
}

func (work *Workspace) Tick(ctx context.Context, now time.Time, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	if work.compilations == nil {
		logger.Error("schedule", "err", errRuntimeUnavailable)
		return
	}
	due, err := work.dueSpaces(ctx, now)
	if err != nil {
		logger.Error("schedule", "err", err)
		return
	}
	var group errgroup.Group
	group.SetLimit(work.compilations.Parallelism())
	for _, id := range due {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			if ctx.Err() == nil {
				if _, err := work.Refresh(ctx, id, false, nil); err != nil {
					logger.Error("scheduled refresh", "space", id, "err", err)
				}
			}
			return nil
		})
	}
	_ = group.Wait()
}
