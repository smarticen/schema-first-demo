// Only the pattern replay copies this model into its temporary module.
package domain

import (
	"errors"

	"github.com/google/uuid"
)

type SavedFilter struct {
	ID uuid.UUID
}

var ErrSavedFilterInvalidArgument = errors.New("invalid filter")
