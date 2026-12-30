package biz

import (
	"context"

	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
)

// A slot belongs to one source in one space. Its previous association is
// read from storage, never from the incoming source revision.
type sourceBinding struct {
	space, source, slot, original string
}

func configBindings(space, id string, attrs map[string]string) (map[string]sourceBinding, error) {
	links := map[string]sourceBinding{}
	raw := attrs["@targets"]
	if raw == "" {
		if schema := attrs["schema_id"]; schema != "" {
			links[""] = sourceBinding{space, id, "", schema}
		}
		return links, nil
	}
	var rows []*source.Classification
	if strictSource([]byte(raw), &rows) != nil || rows == nil || len(rows) > 64 {
		return nil, invalid("请检查原稿归类")
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if err := validateTarget(row, seen, len(rows) > 1); err != nil {
			return nil, err
		}
		seen[row.Key] = true
		links[row.Key] = sourceBinding{space, id, row.Key, row.SchemaId}
	}
	return links, nil
}

// Follow only committed edges. A new source, a different slot, an explicit
// archive, a cycle, and a draft-only destination all fail closed.
type releasedRoutes struct {
	now, archived definitions
	moves         map[string]retirement
}

func (r releasedRoutes) follow(before, after sourceBinding) *blueprint {
	if before != after || after.source == "" || after.original == "" {
		return nil
	}
	id := after.original
	for hops := 0; hops < len(r.archived); hops++ {
		old, edge := r.archived[id], r.moves[id]
		if old == nil || old.SpaceId != after.space || edge.strategy != "merge" {
			return nil
		}
		id = edge.target
		if dst := r.now[id]; dst != nil && dst.SpaceId == after.space && r.archived[id] == nil {
			return dst
		}
	}
	return nil
}

func (work *Workspace) validateSourceTypes(ctx context.Context, item, previous *gen.Source) error {
	links, err := configBindings(item.SpaceId, item.ID.String(), item.Config)
	if err != nil || len(links) == 0 {
		return err
	}
	h := schemaHistory{archived: definitions{}, exits: map[string]retirement{}}
	if err = h.loadArchives(ctx, work.store, item.SpaceId); err != nil {
		return err
	}
	var inherited []sourceBinding
	for _, edge := range links {
		if h.archived[edge.original] != nil {
			inherited = append(inherited, edge)
			continue
		}
		t, err := work.schemas.GetMetaSchema(ctx, uuidFrom(edge.original))
		if err != nil || t.SpaceId != item.SpaceId || t.ID.String() != edge.original {
			return gen.ErrMetaSchemaNotFound
		}
	}
	if len(inherited) == 0 {
		return nil
	}
	return h.validateInherited(ctx, work.store, previous, inherited)
}

func (h schemaHistory) validateInherited(ctx context.Context, db gen.Statements, previous *gen.Source, inherited []sourceBinding) error {
	if previous == nil {
		return gen.ErrMetaSchemaNotFound
	}
	before, err := configBindings(previous.SpaceId, previous.ID.String(), previous.Config)
	if err != nil {
		return err
	}
	current, err := publishedDefinitions(ctx, db, previous.SpaceId)
	if err != nil {
		return err
	}
	r := releasedRoutes{current, h.archived, h.exits}
	for _, edge := range inherited {
		if r.follow(before[edge.slot], edge) == nil {
			return gen.ErrMetaSchemaNotFound
		}
	}
	return nil
}

func (e *evolution) classificationType(s Snapshot, row *source.Classification) *blueprint {
	if row == nil {
		return nil
	}
	if e.ledger.archived[row.SchemaId] == nil {
		return e.queued[row.SchemaId]
	}
	before, err := configBindings(s.Space, s.ID, s.Attributes)
	if err != nil {
		return nil
	}
	r := releasedRoutes{e.published, e.ledger.archived, e.ledger.exits}
	return r.follow(before[row.Key], sourceBinding{s.Space, s.ID, row.Key, row.SchemaId})
}
