package biz

import (
	"encoding/json"
	"errors"
	"strings"

	kratos "github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/app/internal/connector"
)

const (
	syncProblem  = "source_sync_failed"
	parseProblem = "parse_error"
)

// Keep the original failure phase in the existing detail column. The
// connector API still returns just the human-readable description.
type sourceProblem struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

func encodeProblem(err error) string {
	kind := syncProblem
	var parsed *connector.ParseError
	if errors.As(err, &parsed) {
		kind = parseProblem
	}
	return string(definitionJSON(sourceProblem{kind, problemMessage(err)}))
}

// Use the human description of a business error. The formatted Error()
// string also includes the transport code, metadata and internal cause.
func problemMessage(err error) string {
	if err == nil {
		return ""
	}
	var input *kratos.Error
	if errors.As(err, &input) && input.Message != "" {
		return input.Message
	}
	return err.Error()
}

func storedProblem(external, value string) sourceProblem {
	var problem sourceProblem
	if json.Unmarshal([]byte(value), &problem) == nil && problem.Message != "" &&
		(problem.Kind == syncProblem || problem.Kind == parseProblem) {
		return problem
	}
	// Historical item records did not distinguish failed downloads from
	// unreadable files. Avoid assigning an unobserved cause to those rows.
	if external != "" {
		return sourceProblem{"document_error", value}
	}
	return sourceProblem{syncProblem, value}
}

// Declaration registration predates typed failure storage. Its error text
// is part of the immutable ledger, so clean the display value only.
func declarationProblem(detail string) string {
	if _, message, ok := strings.Cut(detail, " message = "); ok {
		if text, _, found := strings.Cut(message, " metadata = "); found {
			return text
		}
	}
	return detail
}

// Only read-only local observation checks may return this marker. Sync can
// commit their diagnostic without committing a partially written revision.
type rejectedInput struct{ error }

func (e rejectedInput) Unwrap() error { return e.error }
