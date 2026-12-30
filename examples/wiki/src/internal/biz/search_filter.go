package biz

import (
	"slices"
	"strings"

	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

func (q *searchSet) canonical(name string) string {
	if key, exact := q.exactSubject(name); exact {
		return key
	}
	// Normalize only a human title for alias lookup. Addresses returned
	// by that lookup, including case and whitespace, are exact identities.
	if matches := q.aliases[normalized(name)]; len(matches) == 1 {
		return matches[0]
	}
	return name
}
func matchesKind(kind string, t *blueprint, id string) bool {
	return kind == "" || kind == id || id == "" && kind == "sources" || t != nil && kind == t.SchemaKey
}
func (q *searchSet) accepts(t *blueprint, id string, fields map[string]string) bool {
	if !matchesKind(q.req.NodeType, t, id) {
		return false
	}
	for key, wanted := range q.req.Filters {
		field := propertyByKey(t, key)
		if field == nil {
			return false
		}
		if field.Applicability {
			continue
		}
		if propertyControl(field) != "relation" {
			if !filtersMatch(t, fields, map[string]string{key: wanted}) {
				return false
			}
			continue
		}
		if !slices.ContainsFunc(choices(fields[key]), func(v string) bool { return q.sameSubject(v, wanted) }) {
			return false
		}
	}
	return q.pairedFilters(t, fields)
}

func (q *searchSet) allowed(ref string) bool {
	key, _, _ := strings.Cut(ref, "#")
	source := q.sources[key]
	if source == nil {
		return false
	}
	return q.matchesSource(source.SourceId, source.SourceType)
}

func (q *searchSet) matchesSource(id, kind string) bool {
	return (q.req.SourceId == "" || q.req.SourceId == id || q.mirrors[id]) &&
		(q.req.SourceType == "" || q.req.SourceType == kind)
}
func (q *searchSet) filter() {
	lexical := lexicalQuery(q.req.Query)
	for id, row := range q.results {
		hit := row.hit
		if !q.checkSupport(row) {
			delete(q.results, id)
			continue
		}
		before := len(hit.AssetIds)
		hit.AssetIds = slices.DeleteFunc(hit.AssetIds, func(ref string) bool {
			return !slices.Contains(hit.CitationIds[:row.main], mediaEvidence(ref))
		})
		if len(hit.AssetIds) != before {
			// The precomputed joint vector cannot be separated into retained
			// and excluded frames. No credit may flow from a hidden frame.
			row.visual, row.semantic, row.closest = 0, 0, ""
		}
		hit.SourceId, hit.Version, hit.Anchor = splitRef(hit.CitationIds[0])
		q.rankMedia(row)
		row.text = lexical.strength(row.text, hit)
	}
}

type lexicalMatch struct {
	text         string
	codes, words []string
}

func lexicalQuery(text string) lexicalMatch {
	query := normalized(text)
	return lexicalMatch{query, identifier.FindAllString(query, -1), queryWords(query)}
}

func (q lexicalMatch) strength(fts float64, hit *retrieve.SearchHit) float64 {
	if fts <= 0 {
		return 0
	}
	corpus := normalized(hit.Title + " " + hit.Snippet)
	if len(q.codes) > 0 {
		return q.identifierScore(fts, corpus)
	}
	if strings.Contains(corpus, q.text) {
		return fts + 100
	}
	// Avoid filling a large budget with unrelated matches on a common
	// single token. A short question can still match one meaningful term.
	tokens := q.words
	n := 0
	for _, word := range tokens {
		if strings.Contains(corpus, word) {
			n++
		}
	}
	if len(tokens) > 2 && n*4 < len(tokens) {
		return 0
	}
	return fts
}

// Exact code tokens outrank a partial phrase. A longer identifier
// containing the requested prefix is never an exact lexical signal.
func (q lexicalMatch) identifierScore(fts float64, corpus string) float64 {
	present := identifier.FindAllString(corpus, -1)
	found := 0
	for _, code := range q.codes {
		if slices.Contains(present, code) {
			found++
		}
	}
	if found == 0 {
		return 0
	}
	if found != len(q.codes) || !strings.Contains(corpus, q.text) {
		return fts + 50
	}
	return fts + 100
}
