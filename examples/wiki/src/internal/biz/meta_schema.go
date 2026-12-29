package biz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

func (work *Workspace) CreateMetaSchema(ctx context.Context, item *gen.MetaSchema) (*gen.MetaSchema, error) {
	if err := work.validateBlueprint(ctx, item); err != nil {
		return nil, err
	}
	return work.schemas.CreateMetaSchema(ctx, item)
}

func (work *Workspace) UpdateMetaSchema(ctx context.Context, item *gen.MetaSchema) (*gen.MetaSchema, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	_, keys, err := work.Diff(ctx, item.ID.String(), item.Properties, item.Blocks)
	if err != nil {
		return nil, err
	}
	if len(keys) > 0 {
		return nil, gen.ErrMetaSchemaInvalidArgument
	}
	if err := work.validateBlueprint(ctx, item); err != nil {
		return nil, err
	}
	return work.schemas.UpdateMetaSchema(ctx, item)
}

func choices(list string) []string {
	return strings.FieldsFunc(list, func(value rune) bool { return strings.ContainsRune(",，、\n", value) })
}
func includesChoice(list, value string) bool {
	return slices.ContainsFunc(choices(list), func(option string) bool { return strings.TrimSpace(option) == strings.TrimSpace(value) })
}

func validInstancePolicy(policy, choices string) bool {
	return policy == "free" || (policy == "suggested" || policy == "strict") && choices != ""
}

func (work *Workspace) validateBlueprint(ctx context.Context, item *gen.MetaSchema) error {
	if item == nil {
		return gen.ErrMetaSchemaInvalidArgument
	}
	if item.Kind == "" {
		item.Kind = "entity"
	}
	if item.InstancePolicy == "" {
		item.InstancePolicy = "free"
	}
	if item.Kind != "entity" && item.Kind != "record" {
		return invalid("请选择实体或记录")
	}
	if !validInstancePolicy(item.InstancePolicy, strings.TrimSpace(item.InstanceList)) {
		return invalid("请填写实体清单")
	}
	return work.validateProperties(ctx, item)
}
func (work *Workspace) validateProperties(ctx context.Context, item *gen.MetaSchema) error {
	var fields []Field
	if len(item.Properties) > 0 && json.Unmarshal(item.Properties, &fields) != nil {
		return gen.ErrMetaSchemaInvalidArgument
	}
	for _, field := range fields {
		if field.Policy == "strict" && strings.TrimSpace(field.Options) == "" {
			return invalid("请填写固定取值")
		}
		if field.Type != "relation" {
			continue
		}
		target, err := work.schemas.GetMetaSchema(ctx, uuidFrom(field.Target))
		if err != nil {
			return err
		}
		if target.SpaceId != item.SpaceId || target.Kind == "record" || target.ID == item.ID {
			return invalid("关联目标必须是同一空间的其他实体类型")
		}
	}
	return nil
}
