package biz

import (
	"strings"

	"github.com/google/uuid"
)

// A stable ID or wiki address always uses the exact lookup path, even
// when its page is hidden, withdrawn or never existed. Otherwise a visible
// label equal to the unavailable reference could impersonate that topic.
// Such a label remains a valid business name and can be selected by ID.
func exactReference(v string) bool {
	if len(v) == 36 && uuid.Validate(v) == nil {
		return true
	}
	prefix, _, path := strings.Cut(v, "/")
	return path && keySyntax.MatchString(prefix) && (prefix == "sources" || strings.HasSuffix(v, ".md"))
}

func (q *searchSet) exactSubject(v string) (string, bool) {
	if key, ok := q.topicKeys[v]; ok {
		return key, true
	}
	if q.entities[v] != nil {
		return v, true
	}
	if key, ok := q.redirected[v]; ok {
		return key, true
	}
	return "", exactReference(v)
}

func (q *searchSet) sameSubject(a, b string) bool {
	key := q.canonical(a)
	return key != "" && key == q.canonical(b)
}
