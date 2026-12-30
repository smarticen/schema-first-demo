package biz

import (
	"context"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
)

// A confirmed answer is possible only on a published subject whose own
// type declares the question. Such subjects always need the full inventory,
// even if their own sources contain no declarations. Copies also need the
// full dependency closure. A plain page only needs its frozen observations.
func (work *Workspace) pageWorld(ctx context.Context, c *candidate) (*factWorld, error) {
	space := c.page.SpaceId
	types, err := publishedDefinitions(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	if b := types[c.page.SchemaId]; b != nil && len(b.Questions) > 0 {
		return work.fullWorld(ctx, space, types)
	}
	copies, err := work.hasCopies(ctx, space)
	if err != nil {
		return nil, err
	}
	if copies {
		return work.fullWorld(ctx, space, types)
	}
	empty := newEvidence()
	inv := &inventory{space: space, docs: map[string]*originalDocument{}, prior: empty}
	rows := c.citedVersions()
	if len(rows) > 0 {
		err = readRows(ops.SpaceID(space).ReadEvidence(ctx, work.store.Q(ctx), string(definitionJSON(rows)))).each(func(record queries.ReadEvidenceRow) error {
			// The query returns an empty head for a pending source even
			// while its last complete version is still on disk.
			if record.SyncCursor != "" && record.Cursor == record.SyncCursor {
				inv.docs[record.SourceID] = &originalDocument{id: record.SourceID, revision: record.Cursor}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return &factWorld{inv: inv, catalog: &factCatalog{definitions: types}, now: empty}, nil
}

func (c *candidate) citedVersions() [][2]string {
	var out [][2]string
	seen := make(map[[2]string]bool)
	add := func(refs []string) {
		for _, ref := range refs {
			id, version, _ := splitRef(ref)
			key := [2]string{id, version}
			if id != "" && version != "" && !seen[key] {
				out = append(out, key)
				seen[key] = true
			}
		}
	}
	c.eachReference(add)
	return out
}

func (c *candidate) eachReference(add func([]string)) {
	add(c.page.SourceRefs)
	for _, e := range c.entries {
		if e == nil {
			continue
		}
		add(e.Evidence)
		for _, g := range e.Support {
			if g != nil {
				add(g.Required)
			}
		}
		for _, s := range e.Scopes {
			if s != nil {
				add(s.ContextEvidence)
			}
		}
	}
	for _, f := range c.facts {
		if f != nil {
			add(f.Evidence)
		}
	}
}
