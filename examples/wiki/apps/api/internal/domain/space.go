package domain

import (
	"time"

	spacev1 "example.com/wiki/api/space/v1"
	"github.com/google/uuid"
)

var (
	ErrSpaceNotFound        = spacev1.DefaultErrorSpaceNotFound()
	ErrSpaceInvalidArgument = spacev1.DefaultErrorSpaceInvalidArgument()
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
