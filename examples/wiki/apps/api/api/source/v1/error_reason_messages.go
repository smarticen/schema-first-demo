package sourcev1

import (
	errors "github.com/go-kratos/kratos/v3/errors"
)

// DefaultErrorSourceNotFound returns SOURCE_NOT_FOUND with its declared default message.
func DefaultErrorSourceNotFound() *errors.Error {
	return ErrorSourceNotFound("%s", "source not found").WithMetadata(map[string]string{"i18n_key": "err.source.not_found"})
}

// DefaultErrorSourceInvalidArgument returns SOURCE_INVALID_ARGUMENT with its declared default message.
func DefaultErrorSourceInvalidArgument() *errors.Error {
	return ErrorSourceInvalidArgument("%s", "invalid source argument").WithMetadata(map[string]string{"i18n_key": "err.source.invalid_argument"})
}
