package sfopts

import (
	"regexp"
	"strconv"
	"strings"
)

var codeCommentRe = regexp.MustCompile(`@code=(\d{3})`)

// LegacyErrorStatus resolves the status convention when no annotation sets it.
func LegacyErrorStatus(reason, comment string) uint32 {
	if m := codeCommentRe.FindStringSubmatch(comment); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 400 && n < 600 {
			return uint32(n)
		}
	}
	switch {
	case strings.HasSuffix(reason, "NOT_FOUND"):
		return 404
	case strings.HasSuffix(reason, "INVALID_ARGUMENT"), strings.HasSuffix(reason, "BAD_REQUEST"):
		return 400
	case strings.HasSuffix(reason, "UNAUTHENTICATED"), strings.HasSuffix(reason, "UNAUTHORIZED"):
		return 401
	case strings.HasSuffix(reason, "PERMISSION_DENIED"), strings.HasSuffix(reason, "FORBIDDEN"):
		return 403
	case strings.HasSuffix(reason, "ALREADY_EXISTS"), strings.HasSuffix(reason, "CONFLICT"):
		return 409
	case strings.HasSuffix(reason, "TOO_MANY_REQUESTS"), strings.HasSuffix(reason, "RATE_LIMITED"):
		return 429
	case strings.HasSuffix(reason, "UNAVAILABLE"):
		return 503
	default:
		return 500
	}
}
