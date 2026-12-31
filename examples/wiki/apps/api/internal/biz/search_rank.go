package biz

import (
	"cmp"
	"container/heap"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"
	"github.com/samber/lo/it"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
)

// Reciprocal rank fusion resets ranks per channel and signal, after every
// hard filter. Lexical rank and cosine do not share a scale.
func (q *searchSet) score() {
	active := make([]*scored, 0, len(q.results))
	for _, value := range []func(*scored) float64{
		func(s *scored) float64 { return s.text },
		func(s *scored) float64 { return s.semantic },
		func(s *scored) float64 { return s.visual },
	} {
		active = slices.AppendSeq(active[:0], it.Filter(maps.Values(q.results), func(r *scored) bool { return value(r) > 0 }))
		slices.SortFunc(active, func(a, b *scored) int {
			if order := cmp.Compare(value(b), value(a)); order != 0 {
				return order
			}
			return stableHit(a, b)
		})
		var ranks [2]int
		for _, r := range active {
			channel := lo.Ternary(r.raw, 1, 0)
			ranks[channel]++
			r.hit.Score += 1.0 / float64(60+ranks[channel])
		}
	}
	q.promote()
	for _, row := range q.results {
		row.applyWeight(q.precise)
	}
}

func (row *scored) applyWeight(precise bool) {
	h := row.hit
	if h.Fresh {
		row.weight *= 1.3
	}
	if h.Quality == "conflict" || h.Quality == "pending" {
		row.weight *= 0.65
	}
	if precise && row.text >= 50 {
		row.weight *= 1.5
	}
	h.Score *= row.weight
}

func (q *searchSet) promote() {
	// Select the best eligible original once per entry. Repetition of a
	// paragraph and Go map iteration order must not change the ranking.
	best := map[int64]*scored{}
	for raw, targets := range q.lifts {
		src := q.results[raw]
		if src == nil || !src.raw || src.hit.Score <= 0 {
			continue
		}
		for _, id := range targets {
			dest := q.results[id]
			if (best[id] == nil || rankOrder(src, best[id]) < 0) && liftsEntry(src, dest) {
				best[id] = src
			}
		}
	}
	for id, src := range best {
		boost(q.results[id], src)
	}
}

func liftsEntry(src, dest *scored) bool {
	if dest == nil || !slices.Contains(dest.hit.CitationIds[:dest.main], src.hit.CitationIds[0]) {
		return false
	}
	if dest.unlinked {
		// The original is still readable but may match text from the
		// removed link. Only an independently retained image can lift it.
		return src.visual > 0 && len(src.hit.AssetIds) > 0 && slices.Contains(dest.hit.AssetIds, src.hit.AssetIds[0])
	}
	// A picture can identify a particular step within a shared paragraph.
	// Its image-only signal must not lift every other step on the paragraph.
	if src.text == 0 && (src.visual > 0 || src.semantic > 0) && len(src.hit.AssetIds) > 0 {
		return slices.Contains(dest.hit.AssetIds, src.hit.AssetIds[0])
	}
	return true
}
func boost(dest, src *scored) {
	// A paragraph can support several steps. Each gets at most one lift
	// per source, and only after passing its own applicability guard.
	dest.hit.Score = max(dest.hit.Score, src.hit.Score*0.9) + src.hit.Score*0.12
	if src.visual > 0 || src.semantic > 0 {
		preferImage(dest.hit.AssetIds, src.hit.AssetIds...)
	}
}

// Rebuilding an index may reallocate numeric chunk IDs. Tie-breaking
// depends only on stable page/anchor identities and the frozen revision.
func stableHit(a, b *scored) int {
	x, y := a.hit, b.hit
	if c := cmp.Compare(x.PageKey, y.PageKey); c != 0 {
		return c
	}
	if x.PageKey != "" {
		// Compare the whole procedure key before the step. Mixing step
		// and source order between procedures would not be transitive.
		if c := cmp.Or(cmp.Compare(x.BlockKey, y.BlockKey), cmp.Compare(x.StepNo, y.StepNo)); c != 0 {
			return c
		}
	}
	return cmp.Or(cmp.Compare(x.SourceId, y.SourceId), cmp.Compare(x.EntryId, y.EntryId),
		cmp.Compare(x.Anchor, y.Anchor), cmp.Compare(x.Version, y.Version))
}

func rankOrder(a, b *scored) int {
	if c := cmp.Compare(b.hit.Score, a.hit.Score); c != 0 {
		return c
	}
	return stableHit(a, b)
}

func channelHits(rows map[int64]*scored, raw bool) []*scored {
	return lo.FilterValues(rows, func(_ int64, row *scored) bool { return row.raw == raw && row.hit.Score > 0 })
}

// RRF and evidence checks have already examined every candidate. Only
// now can we bound the final presentation sort by the delivery budget.
type worstFirst []*scored

func (h worstFirst) Len() int           { return len(h) }
func (h worstFirst) Less(i, j int) bool { return rankOrder(h[i], h[j]) > 0 }
func (h worstFirst) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *worstFirst) Push(v any)        { *h = append(*h, v.(*scored)) }
func (h *worstFirst) Pop() any {
	last := len(*h) - 1
	v := (*h)[last]
	(*h)[last] = nil
	*h = (*h)[:last]
	return v
}

func topHits(rows []*scored, limit int) []*scored {
	if limit <= 0 {
		return nil
	}
	if len(rows) > limit {
		best := worstFirst(rows[:limit])
		heap.Init(&best)
		for _, row := range rows[limit:] {
			if rankOrder(row, best[0]) < 0 {
				best[0] = row
				heap.Fix(&best, 0)
			}
		}
		rows = best
	}
	slices.SortFunc(rows, rankOrder)
	return rows
}

func (q *searchSet) selectHits(limit int) *retrieve.SearchKnowledgeResponse {
	if q.referenceBudget > 0 {
		limit = min(limit, q.referenceBudget)
	}
	out := &retrieve.SearchKnowledgeResponse{ResolvedSources: map[string]*retrieve.ResolvedSource{},
		ResolvedAssets: map[string]*retrieve.GetRawAssetResponse{}, RetrievalMode: q.mode}
	wiki := topHits(channelHits(q.results, false), limit)
	// Any number of high-ranked originals can be wholly covered. Keep
	// the complete raw channel until the last quota transfer is settled.
	raw := channelHits(q.results, true)
	// Keep the odd slot for direct error-code or picture evidence.
	budget := lo.Ternary(q.precise, limit/2, (limit*6+5)/10)
	covered := map[string][]*retrieve.SearchHit{}
	// Borrowed slots may cover more originals. Transfer until the budget
	// is full or the Wiki channel is exhausted.
	for {
		for _, row := range wiki[len(out.WikiHits):min(budget, len(wiki))] {
			out.WikiHits = append(out.WikiHits, row.hit)
			// A contextual catalog can qualify a claim without quoting it.
			for _, ref := range row.hit.CitationIds[:row.main] {
				covered[ref] = append(covered[ref], row.hit)
			}
		}
		raw = q.supplement(raw, covered)
		budget = limit - len(raw)
		if budget <= len(out.WikiHits) || len(out.WikiHits) == len(wiki) {
			break
		}
	}
	for _, row := range topHits(raw, limit-len(out.WikiHits)) {
		out.RawHits = append(out.RawHits, row.hit)
	}
	checkProcedurePrefixes(out.WikiHits)
	out.Hits = out.WikiHits
	return out
}

func (q *searchSet) supplement(rows []*scored, covered map[string][]*retrieve.SearchHit) []*scored {
	codes := lexicalMatch{codes: identifier.FindAllString(normalized(q.req.Query), -1)}
	return slices.DeleteFunc(rows, func(r *scored) bool {
		if r.hit.Fresh || r.visual > 0 || len(r.hit.AssetIds) > 0 && r.semantic > 0 {
			return false
		}
		summaries := covered[r.hit.CitationIds[0]]
		if len(summaries) == 0 {
			return false
		}
		if len(codes.codes) != 0 && codes.identifierScore(0, normalized(r.hit.Title+" "+r.hit.Snippet)) > 0 {
			return false
		}
		return slices.ContainsFunc(summaries, func(summary *retrieve.SearchHit) bool {
			return coversOriginal(summary, r.hit)
		})
	})
}

// The same directly cited anchor and one complete excerpt must preserve
// the raw item's scope, references and media. Never stitch snippets together.
func coversOriginal(summary, raw *retrieve.SearchHit) bool {
	text := normalized(raw.Snippet)
	if text == "" || !strings.Contains(normalized(summary.Snippet), text) || raw.Subject != "" && raw.Subject != summary.Subject {
		return false
	}
	for key, value := range raw.Conditions {
		if actual, ok := summary.Conditions[key]; !ok || actual != value {
			return false
		}
	}
	return lo.Every(summary.CitationIds, raw.CitationIds) && lo.Every(summary.AssetIds, raw.AssetIds)
}

// A search can quote a single step. To recommend it as an instruction,
// check the prefix in a private slice, preserving descending API scores.
func checkProcedurePrefixes(hits []*retrieve.SearchHit) {
	numbered := it.Filter(slices.Values(hits), func(h *retrieve.SearchHit) bool { return h.StepNo > 0 })
	groups := it.GroupBy(numbered, func(h *retrieve.SearchHit) [2]string { return [2]string{h.PageKey, h.BlockKey} })
	for _, steps := range groups {
		slices.SortStableFunc(steps, func(a, b *retrieve.SearchHit) int { return cmp.Compare(a.StepNo, b.StepNo) })
		confirmed := true
		for j, h := range steps {
			confirmed = confirmed && h.Authoritative && int(h.StepNo) == j+1
			h.Authoritative = confirmed
		}
	}
}
