package biz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	"github.com/google/uuid"
)

var (
	ErrMetaSchemaNotFound        = metaschemav1.ErrorMetaSchemaNotFound("meta_schema not found")
	ErrMetaSchemaInvalidArgument = metaschemav1.ErrorMetaSchemaInvalidArgument("invalid meta_schema argument")
)

type MetaSchemaStatus int32

const (
	MetaSchemaStatusUnspecified MetaSchemaStatus = 0
	MetaSchemaStatusActive      MetaSchemaStatus = 1
	MetaSchemaStatusDeleted     MetaSchemaStatus = 2
)

// MetaSchema is the MetaSchema domain object (DO).
type MetaSchema struct {
	ID                                 uuid.UUID
	SpaceId                            string
	SchemaKey                          string
	Title                              string
	Version                            int64
	Properties                         json.RawMessage
	Blocks                             json.RawMessage
	Status                             MetaSchemaStatus
	CreatedAt                          time.Time
	UpdatedAt                          time.Time
	Kind, InstancePolicy, InstanceList string
}

// MetaSchemaRepo is the persistence interface for MetaSchema.
type MetaSchemaRepo interface {
	FindByID(context.Context, uuid.UUID) (*MetaSchema, error)
	ListMetaSchemas(context.Context, ...ListOption) ([]*MetaSchema, error)
	CreateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	UpdateMetaSchema(context.Context, *MetaSchema) (*MetaSchema, error)
	DeleteMetaSchema(context.Context, uuid.UUID) error
}

// MetaSchemaUsecase coordinates MetaSchema business logic.
type MetaSchemaUsecase struct {
	repo   MetaSchemaRepo
	events *EventBus
	space  *SpaceUsecase
}

// NewMetaSchemaUsecase creates a MetaSchemaUsecase.
func NewMetaSchemaUsecase(repo MetaSchemaRepo, events *EventBus, space *SpaceUsecase) *MetaSchemaUsecase {
	return &MetaSchemaUsecase{
		repo:   repo,
		events: events,
		space:  space,
	}
}

func (uc *MetaSchemaUsecase) GetMetaSchema(ctx context.Context, id uuid.UUID) (*MetaSchema, error) {
	if id == uuid.Nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

func (uc *MetaSchemaUsecase) ListMetaSchemas(ctx context.Context, opts ...ListOption) ([]*MetaSchema, error) {
	return uc.repo.ListMetaSchemas(ctx, opts...)
}

func (uc *MetaSchemaUsecase) CreateMetaSchema(ctx context.Context, item *MetaSchema) (*MetaSchema, error) {
	if item == nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	if err := uc.validateBlueprint(ctx, item); err != nil {
		return nil, err
	}
	return uc.repo.CreateMetaSchema(ctx, item)
}

func (uc *MetaSchemaUsecase) UpdateMetaSchema(ctx context.Context, item *MetaSchema) (*MetaSchema, error) {
	if item == nil || item.ID == uuid.Nil {
		return nil, ErrMetaSchemaInvalidArgument
	}
	if err := uc.validateBlueprint(ctx, item); err != nil {
		return nil, err
	}
	return uc.repo.UpdateMetaSchema(ctx, item)
}

func (uc *MetaSchemaUsecase) DeleteMetaSchema(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrMetaSchemaInvalidArgument
	}
	return uc.repo.DeleteMetaSchema(ctx, id)
}
func choices(list string) []string {
	return strings.FieldsFunc(list, func(value rune) bool { return strings.ContainsRune(",，、\n", value) })
}
func includesChoice(list, value string) bool {
	return slices.ContainsFunc(choices(list), func(option string) bool { return strings.TrimSpace(option) == strings.TrimSpace(value) })
}
func (uc *MetaSchemaUsecase) validateBlueprint(ctx context.Context, item *MetaSchema) error {
	if item.Kind == "" {
		item.Kind = "entity"
	}
	if item.InstancePolicy == "" {
		item.InstancePolicy = "free"
	}
	if item.Kind != "entity" && item.Kind != "record" {
		return invalid("请选择实体或记录")
	}
	if !slices.Contains([]string{"free", "suggested", "strict"}, item.InstancePolicy) || item.InstancePolicy != "free" && strings.TrimSpace(item.InstanceList) == "" {
		return invalid("请填写实体清单")
	}
	return uc.validateProperties(ctx, item)
}
func (uc *MetaSchemaUsecase) validateProperties(ctx context.Context, item *MetaSchema) error {
	var fields []Field
	if len(item.Properties) > 0 && json.Unmarshal(item.Properties, &fields) != nil {
		return ErrMetaSchemaInvalidArgument
	}
	for _, field := range fields {
		if field.Policy == "strict" && strings.TrimSpace(field.Options) == "" {
			return invalid("请填写固定取值")
		}
		if field.Type != "relation" {
			continue
		}
		target, err := uc.repo.FindByID(ctx, uuidFrom(field.Target))
		if err != nil {
			return err
		}
		if target.SpaceId != item.SpaceId || target.Kind == "record" || target.ID == item.ID {
			return invalid("关联目标必须是同一空间的其他实体类型")
		}
	}
	return nil
}
