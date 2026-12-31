package biz

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

type schemaHistory struct {
	properties map[string]labelKeys
	labels     map[string]map[string]string
	retired    map[[3]string]bool
	archived   definitions
	exits      map[string]retirement
}

func loadSchemaHistory(ctx context.Context, db domain.Statements, space string) (schemaHistory, error) {
	h := schemaHistory{labels: map[string]map[string]string{}, retired: map[[3]string]bool{}, archived: definitions{}, exits: map[string]retirement{}}
	if err := h.loadProperties(ctx, db, space); err != nil {
		return h, err
	}
	err := readRows(db.Q(ctx).SectionNames(ctx, space)).visit(func(record queries.SectionNamesRow) {
		if h.labels[record.SchemaID] == nil {
			h.labels[record.SchemaID] = map[string]string{}
		}
		h.labels[record.SchemaID][record.Label] = record.BlockKey
	})
	if err != nil {
		return h, err
	}
	err = readRows(db.Q(ctx).RetiredKeys(ctx, space)).visit(func(record queries.RetiredKeysRow) {
		h.retired[[3]string{record.SchemaID, record.Kind, record.ItemKey}] = true
	})
	if err != nil {
		return h, err
	}
	err = h.loadArchives(ctx, db, space)
	h.archived.inheritMeanings(nil)
	return h, err
}

func (h schemaHistory) loadArchives(ctx context.Context, db domain.Statements, space string) error {
	return readRows(db.Q(ctx).ArchivedDefinitions(ctx, space)).each(h.readArchived)
}

func (h schemaHistory) problems(next *blueprint) []string {
	var notes []string
	if h.archived[next.Id] != nil {
		notes = append(notes, "类型标识已退役，请另建类型")
	}
	if slices.ContainsFunc(criteriaIdentities(next), func(id [3]string) bool { return h.retired[id] }) {
		notes = append(notes, "已退役的问题、清单、分支和成员不能复用标识，请新建")
	}
	for _, other := range h.archived {
		if normalized(other.SchemaKey) == normalized(next.SchemaKey) && next.Id != other.Id {
			notes = append(notes, "该类型地址已经退役，请换用新标识")
		}
	}
	return append(notes, h.localKeyProblems(next)...)
}

func (h schemaHistory) localKeyProblems(next *blueprint) []string {
	var notes []string
	for _, b := range next.Blocks {
		if h.retired[[3]string{next.Id, "section", b.Key}] {
			notes = append(notes, "不能重新使用已退役板块的标识："+b.Title)
		}
		key := h.labels[next.Id][normalized(b.Title)]
		if key != "" && key != b.Key {
			notes = append(notes, "名称仍用于识别历史原稿，请换一个板块名："+b.Title)
		}
	}
	for _, f := range next.Properties {
		if h.retired[[3]string{next.Id, "property", f.Key}] {
			notes = append(notes, "不能重新使用已退役属性的标识："+f.Label)
		}
	}
	return notes
}

func (e *evolution) persist(ctx context.Context, db domain.Statements, space string) error {
	// Local names retire within each surviving type. A question or list can
	// move between types, so take that difference over the entire space.
	retire := func(before, after [][3]string) error {
		for _, key := range lo.Without(before, after...) {
			if err := ops.SpaceID(space).SchemaID(key[0]).ItemKey(key[2]).Kind(key[1]).MarkRetiredKey(ctx, db.Q(ctx)); err != nil {
				return err
			}
		}
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(e.published)) {
		before, after := e.published[id], e.queued[id]
		if after == nil {
			if err := ops.SpaceID(space).SchemaID(id).ArchiveDefinition(ctx, db.Q(ctx), string(sealedJSON(before, e.retired[id]))); err != nil {
				return err
			}
			continue
		}
		if err := retire(localIdentities(before), localIdentities(after)); err != nil {
			return err
		}
	}
	if err := retire(e.published.criteriaKeys(), e.queued.criteriaKeys()); err != nil {
		return err
	}
	return e.persistNames(ctx, db, space)
}

func (e *evolution) persistNames(ctx context.Context, db domain.Statements, space string) error {
	for _, types := range []definitions{e.published, e.queued} {
		for _, t := range types {
			schema := ops.SpaceID(space).SchemaID(t.Id)
			for _, f := range t.Properties {
				if err := schema.Label(f.Label).PropertyKey(f.Key).NewPropertyName(ctx, db.Q(ctx)); err != nil {
					return err
				}
			}
			for _, b := range t.Blocks {
				if err := schema.BlockKey(b.Key).Label(normalized(b.Title)).NewSectionName(ctx, db.Q(ctx)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (h schemaHistory) attach(l layout, t *blueprint) layout {
	if t == nil {
		return l
	}
	blocks := lo.KeyBy(t.Blocks, func(b *section) string { return b.Key })
	for title, key := range h.labels[t.Id] {
		l.lookup[title] = blocks[key]
	}
	if len(t.Blocks) == 0 && len(h.labels[t.Id]) > 0 {
		// A retired heading must not fall through to the unstructured fallback.
		l.first = nil
	}
	return l
}

func (p *publicationPlan) archivedSchema(old *domain.WikiPage) *blueprint {
	return cmp.Or(p.schema.queued[old.SchemaId], p.schema.published[old.SchemaId], p.schema.ledger.archived[old.SchemaId])
}
