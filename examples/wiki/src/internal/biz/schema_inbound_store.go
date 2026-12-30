package biz

import (
	"context"
	"database/sql"
	"maps"
	"reflect"
	"slices"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	"github.com/go-kratos/kratos/v3/errors"
)

// These writes share the transaction of RetireSchema. The backing repository
// still performs its version check and normal revision increment per row.
func (work *Workspace) saveInbound(ctx context.Context, m *inboundMerge) error {
	if err := work.applyInbound(ctx, m); err != nil {
		return err
	}
	for _, row := range m.edits {
		if err := work.store.Write(ctx, gen.QueryTrackInboundEdit, m.source.SpaceId, m.source.Id,
			row.consumer, row.kind, row.owner, row.key); err != nil {
			return err
		}
	}
	return nil
}

func (work *Workspace) applyInbound(ctx context.Context, m *inboundMerge) error {
	for _, id := range slices.Sorted(maps.Keys(m.changed)) {
		t := m.changed[id]
		stored, err := work.schemas.GetMetaSchema(ctx, uuidFrom(id))
		if err != nil {
			return err
		}
		if stored.SpaceId != m.source.SpaceId || t.Version != stored.Version {
			return errors.Conflict("VERSION_CONFLICT", "关联类型已有新修改，请重新预览")
		}
		stored.Properties = definitionJSON(t.Properties)
		stored.OrderedSets = definitionJSON(t.OrderedSets)
		stored.CoverageReview = ""
		if _, err = work.schemas.UpdateMetaSchema(ctx, stored); err != nil {
			return err
		}
	}
	return nil
}

func (work *Workspace) reverseInbound(ctx context.Context, e *evolution, space, id string) error {
	rows := []inboundEdit{}
	err := each(ctx, work.store, gen.QueryPendingInboundEdits, func(r *sql.Rows) error {
		var row inboundEdit
		if err := r.Scan(&row.consumer, &row.kind, &row.owner, &row.key); err != nil {
			return err
		}
		rows = append(rows, row)
		return nil
	}, space, id)
	if err != nil || len(rows) == 0 {
		return err
	}
	raw, err := work.schemas.GetMetaSchema(ctx, uuidFrom(id))
	if err != nil {
		return err
	}
	source, err := definition(raw)
	if err != nil {
		return err
	}
	m := &inboundMerge{source: source, target: e.queued[e.retired[id].target], types: maps.Clone(e.queued), changed: definitions{}}
	for _, row := range rows {
		if err = m.undo(row); err != nil {
			return err
		}
	}
	if err = work.applyInbound(ctx, m); err != nil {
		return err
	}
	return work.store.Write(ctx, gen.QueryForgetInboundEdits, space, id)
}

func (m *inboundMerge) undo(row inboundEdit) error {
	current := m.types[row.consumer]
	if current == nil || m.target == nil {
		return invalid("请先撤销关联类型的停用，再恢复原类型")
	}
	switch row.kind {
	case "relation":
		m.undoRelation(current, row.key)
	case "property":
		original := propertyByKey(m.source, row.key)
		if original == nil || !reflect.DeepEqual(original, propertyByKey(current, row.key)) {
			return invalid("沿用的属性已有修改，请核对「" + current.Title + "」再撤销合并")
		}
		t := m.edit(row.consumer)
		t.Properties = slices.DeleteFunc(t.Properties, func(f *property) bool { return f.Key == row.key })
	case "ordered_set":
		original := scopedSet(m.source, row.owner, row.key)
		if original == nil || !reflect.DeepEqual(original, scopedSet(current, row.owner, row.key)) {
			return invalid("沿用的清单已有修改，请核对「" + current.Title + "」再撤销合并")
		}
		t := m.edit(row.consumer)
		t.OrderedSets = slices.DeleteFunc(t.OrderedSets, func(s *meta.OrderedSet) bool { return s.OwnerId == row.owner && s.Id == row.key })
	default:
		return invalid("合并记录不完整，请核对后再撤销")
	}
	return nil
}

func (m *inboundMerge) undoRelation(t *blueprint, key string) {
	for i, f := range t.Properties {
		if f.Key == key && f.ValueType == "relation" && f.TargetType == m.target.Id {
			old := *f
			old.TargetType = m.source.Id
			m.edit(t.Id).Properties[i] = &old
			return
		}
	}
}
