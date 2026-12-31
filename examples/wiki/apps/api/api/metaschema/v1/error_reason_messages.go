package metaschemav1

import (
	errors "github.com/go-kratos/kratos/v3/errors"
)

// DefaultErrorMetaSchemaNotFound returns META_SCHEMA_NOT_FOUND with its declared default message.
func DefaultErrorMetaSchemaNotFound() *errors.Error {
	return ErrorMetaSchemaNotFound("%s", "meta schema not found").WithMetadata(map[string]string{"i18n_key": "err.meta_schema.not_found"})
}

// DefaultErrorMetaSchemaInvalidArgument returns META_SCHEMA_INVALID_ARGUMENT with its declared default message.
func DefaultErrorMetaSchemaInvalidArgument() *errors.Error {
	return ErrorMetaSchemaInvalidArgument("%s", "invalid meta schema argument").WithMetadata(map[string]string{"i18n_key": "err.meta_schema.invalid_argument"})
}

// DefaultErrorMetaSchemaVersionConflict returns META_SCHEMA_VERSION_CONFLICT with its declared default message.
func DefaultErrorMetaSchemaVersionConflict() *errors.Error {
	return ErrorMetaSchemaVersionConflict("%s", "meta schema version conflict").WithMetadata(map[string]string{"i18n_key": "err.meta_schema.version_conflict", "retryable": "true"})
}
