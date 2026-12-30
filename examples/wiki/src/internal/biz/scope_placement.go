package biz

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	gen "example.com/wiki/internal/biz"
)

// Adding a second classification gives the formerly unkeyed first
// classification a new transport key. A key alone cannot determine which
// of two placements inherits the topic, address and original conditions.
type scopePlacement struct {
	snap       Snapshot
	page       *gen.WikiPage
	doc        *inputDocument // nil for historical rows and read-only previews
	purpose    string
	paragraphs map[string]bool
}

func (p *publicationPlan) makePlacement(s Snapshot, page *gen.WikiPage, doc *inputDocument) scopePlacement {
	key := page.IdentityKey
	for _, prefix := range []string{documentOrigin, eventOrigin} {
		if strings.HasPrefix(key, prefix) {
			key = prefix
			break
		}
	}
	texts := map[string]bool{}
	for i, body := range paragraphs(s.Content) {
		if text := strings.TrimSpace(body); text != "" && s.selected("p"+strconv.Itoa(i+1)) {
			texts[text] = true
		}
	}
	return scopePlacement{s, page, doc, key, texts}
}

func (p *publicationPlan) placementCandidate(old, now scopePlacement) bool {
	if old.snap.ID != now.snap.ID || old.snap.Space != now.snap.Space || old.purpose != now.purpose {
		return false
	}
	if old.page.SchemaId != now.page.SchemaId && !p.mergedInto(old.page.SchemaId, now.page.SchemaId) {
		return false
	}
	for body := range old.paragraphs {
		if now.paragraphs[body] {
			return true
		}
	}
	return false
}

func (p *publicationPlan) historicalPlacements(root Snapshot) ([]scopePlacement, error) {
	parts, err := root.routes()
	if err != nil {
		return nil, err
	}
	var old []scopePlacement
	for _, s := range parts {
		pub := p.pointers[s.pointer()]
		page := p.byID[pub.ID]
		if page != nil && !page.Archived && page.SchemaId != "" && page.TopicId != "" && pub.Cursor == s.Cursor {
			old = append(old, p.makePlacement(s, page, nil))
		}
	}
	return old, nil
}

func (p *publicationPlan) matchPlacementSource(root Snapshot, current []scopePlacement) error {
	old, err := p.historicalPlacements(root)
	if err != nil {
		return err
	}
	return p.pairPlacements(old, current)
}

func (p *publicationPlan) pairPlacements(old, now []scopePlacement) error {
	outgoing := make([][]int, len(old))
	incoming := make([]int, len(now))
	same := map[string]bool{}
	for i, a := range old {
		for j, b := range now {
			if !p.placementCandidate(a, b) {
				continue
			}
			outgoing[i] = append(outgoing[i], j)
			incoming[j]++
			if a.snap.Route == b.snap.Route {
				same[a.snap.Route] = true
			}
		}
	}
	for i, a := range old {
		edges := outgoing[i]
		for _, j := range edges {
			b := now[j]
			if same[a.snap.Route] && same[b.snap.Route] {
				continue
			}
			if len(edges) != 1 || incoming[j] != 1 {
				return p.unclearPlacement(a.page)
			}
			if err := p.bindPlacement(a, b); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *publicationPlan) unclearPlacement(page *gen.WikiPage) error {
	return invalid("原稿" + p.visibleTopic(page) + "的归类不能唯一对应原主题，请保留原目标，并为新增目标填写不同的页面主题或事件标识")
}

func (p *publicationPlan) bindPlacement(a, b scopePlacement) error {
	next := identity{b.page.SchemaId, b.page.IdentityKey}
	if key := p.byIdentity[next]; key != "" && key != a.page.PageKey {
		return p.unclearPlacement(a.page)
	}
	if p.priorPlacements == nil {
		p.priorPlacements = map[string]Snapshot{}
	}
	p.priorPlacements[b.snap.pointer()] = a.snap
	if b.doc != nil {
		b.doc.previous = p.pointers[a.snap.pointer()]
		b.doc.reuse = false
		if a.page.SchemaId == b.page.SchemaId {
			p.byIdentity[next] = a.page.PageKey
		}
	}
	return nil
}

// Only changed sources can introduce a new route. Frozen historical
// observations were loaded with the caller's grants by loadHistory.
func (p *publicationPlan) bindPlacements() error {
	if p.inventory == nil || p.inventory.prior == nil || len(p.history) == 0 {
		return nil
	}
	groups := map[string][]scopePlacement{}
	for _, key := range slices.SortedFunc(maps.Keys(p.identity), compareIdentity) {
		c := p.identity[key]
		if c.schema == nil {
			continue
		}
		for i := range c.documents {
			d := &c.documents[i]
			id := d.snap.ID
			ref := id + "@" + p.inventory.prior.Sources[id]
			if p.history[ref].ID == id {
				groups[ref] = append(groups[ref], p.makePlacement(d.snap, c.page, d))
			}
		}
	}
	for _, ref := range slices.Sorted(maps.Keys(groups)) {
		if err := p.matchPlacementSource(p.history[ref], groups[ref]); err != nil {
			return err
		}
	}
	return nil
}

func (p *publicationPlan) projectPlacements(previous Snapshot, parts []Snapshot, next *blueprint) error {
	var current []scopePlacement
	for _, s := range parts {
		origin := s.Attributes["schema_id"]
		if s.Attributes["@targets"] == "[]" || origin != "" && origin != next.Id && !p.mergedInto(origin, next.Id) {
			continue
		}
		id, _, ok := p.identify(next, s)
		if ok {
			page := &gen.WikiPage{IdentityKey: id.name, SchemaId: next.Id}
			current = append(current, p.makePlacement(s, page, nil))
		}
	}
	return p.matchPlacementSource(p.history[previous.ID+"@"+previous.Cursor], current)
}

func (p *publicationPlan) scopePointer(s Snapshot) string {
	if prior, ok := p.priorPlacements[s.pointer()]; ok {
		return prior.pointer()
	}
	return s.pointer()
}
