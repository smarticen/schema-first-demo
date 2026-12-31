package biz

import (
	"context"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"

	"example.com/wiki/internal/domain"
)

func requiresCron(schedule string) bool {
	return schedule != "" && schedule != "manual"
}

func validateSpace(item *domain.Space) error {
	if item == nil {
		return domain.ErrSpaceInvalidArgument
	}
	if requiresCron(item.RefreshSchedule) {
		if _, err := cron.ParseStandard(item.RefreshSchedule); err != nil {
			return invalid("请输入五段式 Cron 或 manual")
		}
	}
	return nil
}

// Creating a space and granting its owner membership share the generated transaction.
func (work *Workspace) BeforeCreateSpace(_ context.Context, item *domain.Space) error {
	return validateSpace(item)
}

func (work *Workspace) AfterCreateSpace(ctx context.Context, item *domain.Space) error {
	return work.Manage(ctx, item.ID.String(), "create", Member{})
}

func (work *Workspace) BeforeUpdateSpace(ctx context.Context, item *domain.Space) error {
	if item == nil || item.ID == uuid.Nil {
		return domain.ErrSpaceInvalidArgument
	}
	if err := validateSpace(item); err != nil {
		return err
	}
	return work.checkRequestPermission(ctx, item.ID.String(), "space:write")
}
