package biz

import (
	"context"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"

	gen "example.com/wiki/internal/biz"
)

func requiresCron(schedule string) bool {
	return schedule != "" && schedule != "manual"
}

func validateSpace(item *gen.Space) error {
	if item == nil {
		return gen.ErrSpaceInvalidArgument
	}
	if requiresCron(item.RefreshSchedule) {
		if _, err := cron.ParseStandard(item.RefreshSchedule); err != nil {
			return invalid("请输入五段式 Cron 或 manual")
		}
	}
	return nil
}

// Creating a space and granting its owner membership form one transaction.
func (work *Workspace) CreateSpace(ctx context.Context, item *gen.Space) (*gen.Space, error) {
	if err := validateSpace(item); err != nil {
		return nil, err
	}
	var result *gen.Space
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = work.spaces.CreateSpace(ctx, item)
		if err != nil {
			return err
		}
		return work.Manage(ctx, result.ID.String(), "create", Member{})
	})
	return result, err
}

func (work *Workspace) UpdateSpace(ctx context.Context, item *gen.Space) (*gen.Space, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, gen.ErrSpaceInvalidArgument
	}
	if err := validateSpace(item); err != nil {
		return nil, err
	}
	var updated *gen.Space
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkRequestPermission(ctx, item.ID.String(), "space:write"); err != nil {
			return err
		}
		var err error
		updated, err = work.spaces.UpdateSpace(ctx, item)
		return err
	})
	return updated, err
}
