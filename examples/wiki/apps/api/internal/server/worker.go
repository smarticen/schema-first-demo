package server

import (
	"context"
	"example.com/wiki/internal/domain"
	"github.com/robfig/cron/v3"
	"log/slog"
	"time"
)

type scheduler struct {
	work   domain.Application
	engine *cron.Cron
	logger *slog.Logger
}

func (schedule *scheduler) Start(ctx context.Context) error {
	_, err := schedule.engine.AddFunc("* * * * *", func() { schedule.work.Tick(ctx, time.Now(), schedule.logger) })
	if err != nil {
		return err
	}
	schedule.engine.Start()
	return nil
}
func (schedule *scheduler) Stop(ctx context.Context) error {
	select {
	case <-schedule.engine.Stop().Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
