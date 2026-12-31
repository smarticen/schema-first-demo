package biz

import (
	"context"

	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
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
	if rows := c.citedVersions(); len(rows) > 0 {
		records, err := ops.SpaceID(space).ReadEvidence(ctx, work.store.Q(ctx), definitionText(rows))
		if err != nil {
			return nil, err
		}
		// A pending source has an empty head even while its last complete version is still on disk.
		inv.docs = lo.FilterSliceToMap(records, func(r queries.ReadEvidenceRow) (string, *originalDocument, bool) {
			return r.SourceID, &originalDocument{id: r.SourceID, revision: r.Cursor}, r.SyncCursor != "" && r.Cursor == r.SyncCursor
		})
	}
	return &factWorld{inv: inv, catalog: &factCatalog{definitions: types}, now: empty}, nil
}

func (c *candidate) citedVersions() [][2]string {
	var out [][2]string
	c.eachReference(func(refs []string) {
		for _, ref := range refs {
			id, version, _ := splitRef(ref)
			if id != "" && version != "" {
				out = append(out, [2]string{id, version})
			}
		}
	})
	return lo.Uniq(out)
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
