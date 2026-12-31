package biz

import (
	"context"
	"maps"
	"reflect"
	"slices"

	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/go-kratos/kratos/v3/errors"
)

type inboundEdit = queries.PendingInboundEditsRow

// These writes share the transaction of RetireSchema. The backing repository
// still performs its version check and normal revision increment per row.
func (work *Workspace) applyInbound(ctx context.Context, m *inboundMerge, journal bool) error {
	if m == nil {
		return nil
	}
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
	if !journal {
		return nil
	}
	return readRows(m.edits, nil).each(func(row inboundEdit) error {
		return ops.SpaceID(m.source.SpaceId).SourceSchema(m.source.Id).ConsumerSchema(row.ConsumerSchema).
			OwnerID(row.OwnerID).SlotID(row.SlotID).SlotKind(row.SlotKind).TrackInboundEdit(ctx, work.store.Q(ctx))
	})
}

func (work *Workspace) reverseInbound(ctx context.Context, e *evolution, space, id string) error {
	rows, err := ops.SpaceID(space).PendingInboundEdits(ctx, work.store.Q(ctx), id)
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
	m := e.newInbound(source, e.queued[e.retired[id].target])
	if err := readRows(rows, nil).each(m.undo); err != nil {
		return err
	}
	if err = work.applyInbound(ctx, m, false); err != nil {
		return err
	}
	return ops.SpaceID(space).ForgetInboundEdits(ctx, work.store.Q(ctx), id)
}

func (m *inboundMerge) undo(row inboundEdit) error {
	current := m.types[row.ConsumerSchema]
	if current == nil || m.target == nil {
		return invalid("请先撤销关联类型的停用，再恢复原类型")
	}
	switch row.SlotKind {
	case "relation":
		m.undoRelation(current, row.SlotID)
	case "property":
		original := propertyByKey(m.source, row.SlotID)
		if original == nil || !reflect.DeepEqual(original, propertyByKey(current, row.SlotID)) {
			return invalid("沿用的属性已有修改，请核对「" + current.Title + "」再撤销合并")
		}
		t := m.edit(row.ConsumerSchema)
		t.Properties = slices.DeleteFunc(t.Properties, func(f *property) bool { return f.Key == row.SlotID })
	case "ordered_set":
		original := scopedSet(m.source, row.OwnerID, row.SlotID)
		if original == nil || !reflect.DeepEqual(original, scopedSet(current, row.OwnerID, row.SlotID)) {
			return invalid("沿用的清单已有修改，请核对「" + current.Title + "」再撤销合并")
		}
		t := m.edit(row.ConsumerSchema)
		t.OrderedSets = slices.DeleteFunc(t.OrderedSets, func(s *meta.OrderedSet) bool {
			return s.OwnerId == row.OwnerID && s.Id == row.SlotID
		})
	default:
		return invalid("合并记录不完整，请核对后再撤销")
	}
	return nil
}

func (m *inboundMerge) undoRelation(t *blueprint, key string) {
	for i, f := range t.Properties {
		if f.Key == key && propertyControl(f) == "relation" && f.TargetType == m.target.Id {
			old := *f
			old.TargetType = m.source.Id
			m.edit(t.Id).Properties[i] = &old
			return
		}
	}
}
