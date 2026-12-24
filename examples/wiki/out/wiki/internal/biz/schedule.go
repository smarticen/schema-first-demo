package biz

import (
	"context"
	"github.com/robfig/cron/v3"
	"log/slog"
	"time"
)

func (work *Workspace) Tick(ctx context.Context, now time.Time, logger *slog.Logger) {
	spaces, err := work.Spaces(ctx)
	if err != nil {
		logger.Error("schedule", "err", err)
		return
	}
	minute := now.Truncate(time.Minute)
	for _, space := range spaces {
		if space.RefreshSchedule == "manual" || space.RefreshSchedule == "" {
			continue
		}
		rule, err := cron.ParseStandard(space.RefreshSchedule)
		if err != nil || !rule.Next(minute.Add(-time.Minute)).Equal(minute) {
			continue
		}
		if _, err := work.Refresh(ctx, space.ID.String(), false, nil); err != nil {
			logger.Error("scheduled refresh", "space", space.ID, "err", err)
		}
	}
}
