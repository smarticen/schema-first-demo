package wikiv1

import (
	errors "github.com/go-kratos/kratos/v3/errors"
)

// DefaultErrorWikiPageNotFound returns WIKI_PAGE_NOT_FOUND with its declared default message.
func DefaultErrorWikiPageNotFound() *errors.Error {
	return ErrorWikiPageNotFound("%s", "wiki page not found").WithMetadata(map[string]string{"i18n_key": "err.wiki_page.not_found"})
}

// DefaultErrorWikiPageInvalidArgument returns WIKI_PAGE_INVALID_ARGUMENT with its declared default message.
func DefaultErrorWikiPageInvalidArgument() *errors.Error {
	return ErrorWikiPageInvalidArgument("%s", "invalid wiki page argument").WithMetadata(map[string]string{"i18n_key": "err.wiki_page.invalid_argument"})
}

// DefaultErrorWikiPageVersionConflict returns WIKI_PAGE_VERSION_CONFLICT with its declared default message.
func DefaultErrorWikiPageVersionConflict() *errors.Error {
	return ErrorWikiPageVersionConflict("%s", "wiki page version conflict").WithMetadata(map[string]string{"i18n_key": "err.wiki_page.version_conflict", "retryable": "true"})
}

func DefaultErrorReadingListNotFound() *errors.Error {
	return ErrorReadingListNotFound("%s", "reading list not found").WithMetadata(map[string]string{"i18n_key": "err.reading_list.not_found"})
}

func DefaultErrorReadingListInvalidArgument() *errors.Error {
	return ErrorReadingListInvalidArgument("%s", "invalid reading list argument").WithMetadata(map[string]string{"i18n_key": "err.reading_list.invalid_argument"})
}

func DefaultErrorReadingListVersionConflict() *errors.Error {
	return ErrorReadingListVersionConflict("%s", "reading list version conflict").WithMetadata(map[string]string{"i18n_key": "err.reading_list.version_conflict"})
}

func DefaultErrorReadingListDuplicateTitle() *errors.Error {
	return ErrorReadingListDuplicateTitle("%s", "duplicate reading list title").WithMetadata(map[string]string{"i18n_key": "err.reading_list.duplicate_title"})
}

func DefaultErrorReadingListPageUnavailable() *errors.Error {
	return ErrorReadingListPageUnavailable("%s", "reading list page unavailable").WithMetadata(map[string]string{"i18n_key": "err.reading_list.page_unavailable"})
}
