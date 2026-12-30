package biz

import (
	"context"
	"maps"
	"math"
	"slices"
	"strings"

	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
)

// A restricted view may omit the full witness. Only consider independent
// quotations if the same resolver can establish a complete witness without
// display filters or a citation budget. Its answer is never returned.
func (q *searchSet) collectReferences(ctx context.Context, work *Workspace, w *factWorld, d *retrieve.FactDecision, budget int) error {
	if d.Status != "unavailable" || len(q.lifts) == 0 || strings.TrimSpace(q.req.Query) == "" || q.req.ImageData != "" || q.req.ImageAssetId != "" {
		return nil
	}
	k := requestedFact(d.Key)
	if k.Owner != k.Topic || k.Primary.Kind == "member" || w.decide(k, factView{budget: math.MaxInt}).Status != "certain" {
		return nil
	}
	gate := referenceGateFor(w, k)
	for id, targets := range q.lifts {
		raw := q.results[id]
		if !gate.matches(q, raw, targets) {
			continue
		}
		if err := q.verifyReference(ctx, work, raw); err != nil {
			return err
		}
	}
	q.referenceBudget = budget
	return nil
}

type referenceGate struct {
	world       *factWorld
	topic, page string
	values      map[string]string
	reserved    map[string]bool
}

func referenceGateFor(w *factWorld, k factKey) referenceGate {
	def, _ := w.catalog.Question(k.Question)
	gate := referenceGate{w, k.Topic, w.catalog.topics[k.Topic].key, map[string]string{}, map[string]bool{}}
	if k.Primary.Kind == "text" {
		gate.values[def.PrimaryField] = k.Primary.Text
	}
	for _, axis := range k.Axes {
		gate.values[axis.Id] = axis.Value
	}
	gate.reserve(w.inv.prior)
	gate.reserve(w.now)
	return gate
}

func (g referenceGate) reserve(cut *evidenceSnapshot) {
	for _, rows := range cut.Rows {
		for _, r := range rows {
			for _, ref := range r.references() {
				id, _, _ := splitRef(ref)
				g.reserved[id] = true
			}
		}
	}
}

func (g referenceGate) independent(h *retrieve.SearchHit) bool {
	inv := g.world.inv
	doc := inv.docs[h.SourceId]
	if doc == nil || doc.derived || doc.marked || doc.issue != "" || g.reserved[h.SourceId] {
		return false
	}
	ref := h.CitationIds[0]
	topics := g.world.catalog.carriers[ref]
	return len(topics) == 1 && topics[0] == g.topic && !inv.expired(ref) && inv.prior.Sources[h.SourceId] == h.Version
}

// Both channels have already passed their hard filters and complete-group
// checks. Require a single anchor, no condition inherited from another
// source, and the exact literal context of the requested point.
func (g referenceGate) single(r *scored) bool {
	if r == nil || r.main != 1 {
		return false
	}
	h := r.hit
	if h.StepNo != 0 || len(h.AssetIds) != 0 || h.Subject != "" || h.Coverage != "covered" || !maps.Equal(h.Conditions, g.values) {
		return false
	}
	return len(h.CitationIds) == 1 && len(h.Support) == 1 && slices.Equal(h.Support[0].Required, h.CitationIds)
}

func (g referenceGate) matches(q *searchSet, r *scored, targets []int64) bool {
	if !g.single(r) || !r.raw || r.text <= 0 || !g.independent(r.hit) {
		return false
	}
	h := r.hit
	if !strings.Contains(normalized(h.Snippet), normalized(q.req.Query)) || !plainReference(h.Snippet) {
		return false
	}
	return slices.ContainsFunc(targets, func(id int64) bool {
		wiki := q.results[id]
		if !g.single(wiki) || !wiki.descriptive {
			return false
		}
		x := wiki.hit
		return x.PageKey == g.page && x.Quality == "quoted" && x.Snippet == h.Snippet && slices.Equal(x.CitationIds, h.CitationIds)
	})
}

func plainReference(text string) bool {
	return !strings.ContainsAny(text, "\r\n\x60[]<>") && !bullet.MatchString(text) && !heading.MatchString(text)
}

func (q *searchSet) verifyReference(ctx context.Context, work *Workspace, r *scored) error {
	h := r.hit
	s, err := work.Read(ctx, q.req.SpaceId, h.SourceId, h.Version)
	if err != nil {
		return err
	}
	text, err := s.Section(h.Anchor)
	if err != nil || text != h.Snippet || len(s.paragraphMedia(h.Anchor, text)) != 0 {
		return nil
	}
	// Only a quotation and its original locator can leave this path.
	r.hit = &retrieve.SearchHit{SourceId: s.ID, Version: s.Cursor, Anchor: h.Anchor, EntryId: h.Anchor,
		Title: s.Name, Snippet: text, Quality: "quoted", CitationIds: h.CitationIds, Support: h.Support}
	r.reference = true
	return nil
}

func independentSummary(item *entry) bool {
	if item.Rule != "summary" || item.AssertionKey != "" || len(item.MediaRefs) != 0 || len(item.Evidence) != 1 || len(item.Support) != 1 {
		return false
	}
	group := item.Support[0]
	return group != nil && group.Excerpt == item.Text && slices.Equal(group.Required, item.Evidence)
}
