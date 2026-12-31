package spacev1

import (
	errors "github.com/go-kratos/kratos/v3/errors"
)

// DefaultErrorSpaceNotFound returns SPACE_NOT_FOUND with its declared default message.
func DefaultErrorSpaceNotFound() *errors.Error {
	return ErrorSpaceNotFound("%s", "space not found").WithMetadata(map[string]string{"i18n_key": "err.space.not_found"})
}

// DefaultErrorSpaceInvalidArgument returns SPACE_INVALID_ARGUMENT with its declared default message.
func DefaultErrorSpaceInvalidArgument() *errors.Error {
	return ErrorSpaceInvalidArgument("%s", "invalid space argument").WithMetadata(map[string]string{"i18n_key": "err.space.invalid_argument"})
}

// DefaultErrorSpaceVersionConflict returns SPACE_VERSION_CONFLICT with its declared default message.
func DefaultErrorSpaceVersionConflict() *errors.Error {
	return ErrorSpaceVersionConflict("%s", "space version conflict").WithMetadata(map[string]string{"i18n_key": "err.space.version_conflict", "retryable": "true"})
}
