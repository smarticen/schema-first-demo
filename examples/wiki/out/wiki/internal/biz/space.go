package biz

import (
	"context"
	"github.com/robfig/cron/v3"
	"time"

	spacev1 "example.com/wiki/api/space/v1"
	"github.com/google/uuid"
)

var (
	ErrSpaceNotFound        = spacev1.ErrorSpaceNotFound("space not found")
	ErrSpaceInvalidArgument = spacev1.ErrorSpaceInvalidArgument("invalid space argument")
)

type SpaceStatus int32

const (
	SpaceStatusUnspecified SpaceStatus = 0
	SpaceStatusActive      SpaceStatus = 1
	SpaceStatusDeleted     SpaceStatus = 2
)

// Space is the Space domain object (DO).
type Space struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Description     string
	RefreshSchedule string
	Version         int64
	Status          SpaceStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SpaceRepo is the persistence interface for Space.
type SpaceRepo interface {
	FindByID(context.Context, uuid.UUID) (*Space, error)
	ListSpaces(context.Context, ...ListOption) ([]*Space, error)
	CreateSpace(context.Context, *Space) (*Space, error)
	UpdateSpace(context.Context, *Space) (*Space, error)
	DeleteSpace(context.Context, uuid.UUID) error
}

// SpaceUsecase coordinates Space business logic.
type SpaceUsecase struct {
	repo   SpaceRepo
	tx     Transaction
	events *EventBus
	audit  *AuditUsecase
}

// NewSpaceUsecase creates a SpaceUsecase.
func NewSpaceUsecase(repo SpaceRepo, tx Transaction, events *EventBus, audit *AuditUsecase) *SpaceUsecase {
	return &SpaceUsecase{
		repo:   repo,
		tx:     tx,
		events: events,
		audit:  audit,
	}
}

func (uc *SpaceUsecase) GetSpace(ctx context.Context, id uuid.UUID) (*Space, error) {
	if id == uuid.Nil {
		return nil, ErrSpaceInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *SpaceUsecase) ListSpaces(ctx context.Context, opts ...ListOption) ([]*Space, error) {
	return uc.repo.ListSpaces(ctx, opts...)
}

func (uc *SpaceUsecase) CreateSpace(ctx context.Context, item *Space) (*Space, error) {
	if item == nil {
		return nil, ErrSpaceInvalidArgument
	}
	if item.RefreshSchedule != "" && item.RefreshSchedule != "manual" {
		if _, err := cron.ParseStandard(item.RefreshSchedule); err != nil {
			return nil, invalid("请输入五段式 Cron 或 manual")
		}
	}
	return uc.repo.CreateSpace(ctx, item)
}

func (uc *SpaceUsecase) UpdateSpace(ctx context.Context, item *Space) (*Space, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrSpaceInvalidArgument
	}
	if item.RefreshSchedule != "" && item.RefreshSchedule != "manual" {
		if _, err := cron.ParseStandard(item.RefreshSchedule); err != nil {
			return nil, invalid("请输入五段式 Cron 或 manual")
		}
	}
	return uc.repo.UpdateSpace(ctx, item)
}

func (uc *SpaceUsecase) DeleteSpace(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrSpaceInvalidArgument
	}
	return uc.repo.DeleteSpace(ctx, id)
}
