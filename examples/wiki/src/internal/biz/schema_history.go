package biz

import (
	"context"
	"database/sql"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
)

type schemaHistory struct {
	properties map[string]labelKeys
	labels     map[string]map[string]string
	retired    map[[3]string]bool
	archived   definitions
	exits      map[string]retirement
}

func loadSchemaHistory(ctx context.Context, db gen.Statements, space string) (schemaHistory, error) {
	h := schemaHistory{labels: map[string]map[string]string{}, retired: map[[3]string]bool{}, archived: definitions{}, exits: map[string]retirement{}}
	if err := h.loadProperties(ctx, db, space); err != nil {
		return h, err
	}
	err := each(ctx, db, gen.QuerySectionNames, func(rows *sql.Rows) error {
		var id, label, key string
		if err := rows.Scan(&id, &label, &key); err != nil {
			return err
		}
		if h.labels[id] == nil {
			h.labels[id] = map[string]string{}
		}
		h.labels[id][label] = key
		return nil
	}, space)
	if err != nil {
		return h, err
	}
	err = each(ctx, db, gen.QueryRetiredKeys, func(rows *sql.Rows) error {
		var key [3]string
		if err := rows.Scan(&key[0], &key[1], &key[2]); err != nil {
			return err
		}
		h.retired[key] = true
		return nil
	}, space)
	if err != nil {
		return h, err
	}
	err = h.loadArchives(ctx, db, space)
	h.archived.inheritMeanings(nil)
	return h, err
}

func (h schemaHistory) loadArchives(ctx context.Context, db gen.Statements, space string) error {
	return each(ctx, db, gen.QueryArchivedDefinitions, func(rows *sql.Rows) error {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		return h.readArchived(raw)
	}, space)
}

func (h schemaHistory) problems(next *blueprint) []string {
	var notes []string
	if h.archived[next.Id] != nil {
		notes = append(notes, "类型标识已退役，请另建类型")
	}
	for _, id := range criteriaIdentities(next) {
		if h.retired[id] {
			notes = append(notes, "已退役的问题、清单、分支和成员不能复用标识，请新建")
			break
		}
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

func (e *evolution) persist(ctx context.Context, db gen.Statements, space string) error {
	for _, id := range slices.Sorted(maps.Keys(e.published)) {
		before, after := e.published[id], e.queued[id]
		if after == nil {
			if err := db.Write(ctx, gen.QueryArchiveDefinition, space, id, string(sealedJSON(before, e.retired[id]))); err != nil {
				return err
			}
			continue
		}
		if err := persistRetiredKeys(ctx, db, space, id, before, after); err != nil {
			return err
		}
	}
	if err := e.persistRetiredCriteria(ctx, db, space); err != nil {
		return err
	}
	return e.persistNames(ctx, db, space)
}

func (e *evolution) persistNames(ctx context.Context, db gen.Statements, space string) error {
	for _, types := range []definitions{e.published, e.queued} {
		for _, t := range types {
			for _, f := range t.Properties {
				if err := db.Write(ctx, gen.QueryNewPropertyName, space, t.Id, f.Label, f.Key); err != nil {
					return err
				}
			}
			for _, b := range t.Blocks {
				if err := db.Write(ctx, gen.QueryNewSectionName, space, t.Id, normalized(b.Title), b.Key); err != nil {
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
	for title, key := range h.labels[t.Id] {
		idx := slices.IndexFunc(t.Blocks, func(b *section) bool { return b.Key == key })
		if idx < 0 {
			l.lookup[title] = nil
			continue
		}
		l.lookup[title] = t.Blocks[idx]
	}
	if len(t.Blocks) == 0 && len(h.labels[t.Id]) > 0 {
		// A retired heading must not fall through to the unstructured fallback.
		l.first = nil
	}
	return l
}

func (p *publicationPlan) archivedSchema(old *gen.WikiPage) *blueprint {
	for _, types := range []definitions{p.schema.queued, p.schema.published, p.schema.ledger.archived} {
		if t := types[old.SchemaId]; t != nil {
			return t
		}
	}
	return nil
}

func persistRetiredKeys(ctx context.Context, db gen.Statements, space, id string, before, after *blueprint) error {
	for _, f := range before.Properties {
		if propertyByKey(after, f.Key) == nil {
			if err := db.Write(ctx, gen.QueryMarkRetiredKey, space, id, "property", f.Key); err != nil {
				return err
			}
		}
	}
	for _, block := range before.Blocks {
		if !slices.ContainsFunc(after.Blocks, func(b *section) bool { return b.Key == block.Key }) {
			if err := db.Write(ctx, gen.QueryMarkRetiredKey, space, id, "section", block.Key); err != nil {
				return err
			}
		}
	}
	return nil
}
