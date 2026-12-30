package biz

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
)

// Check historical copies too. A current document may have a new set of
// references, which says nothing about the requested historical revision.
func (work *Workspace) checkLineage(ctx context.Context, snap Snapshot, historical bool) error {
	refs, err := upstreamRefs(snap)
	if err != nil {
		return err
	}
	chain := caseChain{work: work, space: snap.Space, target: snap.ID, historical: historical, seen: map[string]bool{}}
	for _, ref := range refs {
		if err = chain.check(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}

func (data *State) invalidateCopies(ctx context.Context, snap Snapshot) error {
	if data.afterChange == nil {
		return nil
	}
	return data.afterChange(ctx, snap)
}

// The Library keeps the author's draft. Remove the copied material only
// from the evidence channels: raw results, public shares and page projections.
func (work *Workspace) invalidateCopies(ctx context.Context, snap Snapshot) error {
	lost, err := work.lostSources(ctx, snap.Space, nil)
	if err != nil || len(lost) == 0 {
		return err
	}
	w, err := work.planWithdrawal(ctx, snap.Space, snap.ID, lost)
	if err != nil {
		return err
	}
	return w.apply(ctx, work)
}

// An edit has already advanced the original's cursor. Deletion and preview
// instead evaluate the same inventory with the departing family removed.
func (work *Workspace) lostSources(ctx context.Context, space string, docs []*gen.Source) (map[string]bool, error) {
	lost := make(map[string]bool, len(docs))
	for _, doc := range docs {
		lost[doc.ID.String()] = true
	}
	present, err := work.hasCopies(ctx, space)
	if err != nil || !present {
		return lost, err
	}
	inv, err := work.loadInventory(ctx, space)
	if err != nil {
		return nil, err
	}
	if len(lost) == 0 {
		return inv.invalid, nil
	}
	for id := range lost {
		delete(inv.docs, id)
	}
	inv.checkCopies()
	maps.Copy(lost, inv.invalid)
	return lost, nil
}

func (w *withdrawal) apply(ctx context.Context, work *Workspace) error {
	for _, id := range slices.Sorted(maps.Keys(w.lost)) {
		for _, q := range []gen.Statement{gen.QueryClearRawSearch, gen.QueryClearShares} {
			if err := work.store.Write(ctx, q, w.space, id); err != nil {
				return err
			}
		}
		for _, q := range []gen.Statement{gen.QueryClearRoutes, gen.QueryClearPointer} {
			if err := work.store.Write(ctx, q, id); err != nil {
				return err
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(w.affected)) {
		if err := w.write(ctx, work, key); err != nil {
			return err
		}
	}
	return nil
}

// The SQL view handles pending or missing revisions. Check the actual
// anchors and cycles for the copies participating in this result before
// choosing support groups, so another valid alternative can still win.
func (work *Workspace) checkSearchCopies(ctx context.Context, q *searchSet) error {
	if len(q.latest) == 0 {
		return nil
	}
	var candidates []string
	err := each(ctx, q.db, gen.QueryCandidateCopies, func(row *sql.Rows) error {
		var id string
		if err := row.Scan(&id); err != nil {
			return err
		}
		if q.latest[id] != "" {
			candidates = append(candidates, id)
		}
		return nil
	}, q.req.SpaceId, string(definitionJSON(slices.Collect(maps.Keys(q.latest)))))
	if err != nil {
		return err
	}
	for _, id := range candidates {
		if _, err := work.Read(ctx, q.req.SpaceId, id, ""); err != nil {
			if !errors.Is(err, gen.ErrSourceNotFound) {
				return err
			}
			delete(q.latest, id)
		}
	}
	return nil
}

// A valid revision identifier does not prove a section exists. Read each
// referenced original only once, even when many cases cite its sections.
func (inv *inventory) checkCopyAnchors(ctx context.Context, db gen.Statements) error {
	type citation struct {
		child  *originalDocument
		anchor string
	}
	byParent := map[string][]citation{}
	for _, d := range inv.docs {
		for _, ref := range d.relies {
			id, version, anchor := splitRef(ref)
			if p := inv.docs[id]; p != nil && p.revision == version && !p.brokenLineage {
				byParent[id] = append(byParent[id], citation{d, anchor})
			}
		}
	}
	for id, citations := range byParent {
		s, err := (&State{Statements: db}).Read(ctx, inv.space, id, inv.docs[id].revision)
		if err != nil && !errors.Is(err, gen.ErrSourceNotFound) {
			return err
		}
		for _, ref := range citations {
			if err != nil || !s.hasCaseAnchor(ref.anchor) {
				ref.child.brokenLineage = true
			}
		}
	}
	return nil
}
