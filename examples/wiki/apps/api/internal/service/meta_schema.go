package service

import (
	"context"
	"encoding/json"

	metaschemav1 "example.com/wiki/api/metaschema/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"github.com/google/uuid"
	"go.einride.tech/aip/fieldmask"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultMetaSchemaPageSize = 20

// MetaSchemaService implements metaschemav1.MetaSchemaServiceServer.
type MetaSchemaService struct {
	metaschemav1.UnimplementedMetaSchemaServiceServer

	uc  domain.MetaSchemaActions
	app domain.Application
}

// NewMetaSchemaService creates a MetaSchemaService.
func NewMetaSchemaService(uc domain.MetaSchemaActions, app domain.Application) *MetaSchemaService {
	return &MetaSchemaService{uc: uc, app: app}
}

func (s *MetaSchemaService) CreateMetaSchema(ctx context.Context, req *metaschemav1.CreateMetaSchemaRequest) (*metaschemav1.MetaSchema, error) {
	in := convertMetaSchema(req.GetMetaSchema())
	var item *domain.MetaSchema
	err := s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			if err := s.app.BeforeCreateMetaSchema(ctx, in); err != nil {
				return err
			}
		}
		var err error
		item, err = s.uc.CreateMetaSchema(ctx, in)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertMetaSchemaReply(item), nil
}

func (s *MetaSchemaService) GetMetaSchema(ctx context.Context, req *metaschemav1.GetMetaSchemaRequest) (*metaschemav1.MetaSchema, error) {
	id, err := parseMetaSchemaID(req.GetId())
	if err != nil {
		return nil, err
	}
	item, err := s.uc.GetMetaSchema(ctx, id)
	if err != nil {
		return nil, err
	}
	return convertMetaSchemaReply(item), nil
}

func (s *MetaSchemaService) ListMetaSchemas(ctx context.Context, req *metaschemav1.ListMetaSchemasRequest) (*metaschemav1.MetaSchemaSet, error) {
	if req.PageSize <= 0 {
		req.PageSize = defaultMetaSchemaPageSize
	}
	opts, token, err := meta_schemaQuery.Options(req, domain.ErrMetaSchemaInvalidArgument)
	if err != nil {
		return nil, err
	}
	if scope := req.GetSpaceId(); scope != "" {
		opts = append(opts, aipquery.ListScope("space_id", scope))
	}
	items, err := s.uc.ListMetaSchemas(ctx, opts...)
	if err != nil {
		return nil, err
	}
	resp := &metaschemav1.MetaSchemaSet{}
	resp.MetaSchemas, resp.NextPageToken = aipquery.Page(req, token, items, convertMetaSchemaReply)
	return resp, nil
}

func (s *MetaSchemaService) UpdateMetaSchema(ctx context.Context, req *metaschemav1.UpdateMetaSchemaRequest) (*metaschemav1.MetaSchema, error) {
	in := req.GetMetaSchema()
	mask, err := meta_schemaFields.UpdateMask(in, req.GetUpdateMask(), domain.ErrMetaSchemaInvalidArgument)
	if err != nil {
		return nil, err
	}
	id, err := parseMetaSchemaID(in.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.MetaSchema
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.uc.GetMetaSchema(ctx, id)
		if err != nil {
			return err
		}
		current := convertMetaSchemaReply(stored)
		// fieldmask.Update(empty) would otherwise apply every populated field.
		if len(mask.Paths) == 0 {
			item = stored
			return nil
		}
		fieldmask.Update(mask, current, in)
		if v := in.GetVersion(); v > 0 {
			current.Version = v
		}
		next := convertMetaSchema(current)
		if s.app != nil {
			if err := s.app.BeforeUpdateMetaSchema(ctx, next); err != nil {
				return err
			}
		}
		item, err = s.uc.UpdateMetaSchema(ctx, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return convertMetaSchemaReply(item), nil
}

func (s *MetaSchemaService) DeleteMetaSchema(ctx context.Context, req *metaschemav1.DeleteMetaSchemaRequest) (*emptypb.Empty, error) {
	id, err := parseMetaSchemaID(req.GetId())
	if err != nil {
		return nil, err
	}
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			var err error
			ctx, err = s.app.BeforeDeleteMetaSchema(ctx, id)
			if err != nil {
				return err
			}
		}
		if err := s.uc.DeleteMetaSchema(ctx, id); err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterDeleteMetaSchema(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseMetaSchemaID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrMetaSchemaInvalidArgument
	}
	return parsed, nil
}

func marshalMetaSchemaProtoMsg(m proto.Message) json.RawMessage {
	if m == nil || !m.ProtoReflect().IsValid() {
		return json.RawMessage("{}")
	}
	b, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

func marshalMetaSchemaProtoSlice[T proto.Message](items []T) json.RawMessage {
	if len(items) == 0 {
		return json.RawMessage("[]")
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		out = append(out, marshalMetaSchemaProtoMsg(item))
	}
	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

func unmarshalMetaSchemaProtoSlice[T any, PT interface {
	*T
	proto.Message
}](raw json.RawMessage) []PT {
	if len(raw) == 0 {
		return nil
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil
	}
	out := make([]PT, 0, len(parts))
	for _, p := range parts {
		var v T
		if err := protojson.Unmarshal(p, PT(&v)); err == nil {
			out = append(out, PT(&v))
		}
	}
	return out
}

func convertMetaSchema(in *metaschemav1.MetaSchema) *domain.MetaSchema {
	if in == nil {
		return nil
	}
	id, _ := uuid.Parse(in.GetId())
	out := &domain.MetaSchema{
		ID:             id,
		SpaceId:        in.GetSpaceId(),
		SchemaKey:      in.GetSchemaKey(),
		Title:          in.GetTitle(),
		Version:        in.GetVersion(),
		Properties:     marshalMetaSchemaProtoSlice(in.GetProperties()),
		Blocks:         marshalMetaSchemaProtoSlice(in.GetBlocks()),
		Kind:           in.GetKind(),
		InstancePolicy: in.GetInstancePolicy(),
		InstanceList:   in.GetInstanceList(),
		Hint:           in.GetHint(),
		Backfill:       in.GetBackfill(),
		Questions:      marshalMetaSchemaProtoSlice(in.GetQuestions()),
		OrderedSets:    marshalMetaSchemaProtoSlice(in.GetOrderedSets()),
		CoverageReview: in.GetCoverageReview(),
	}
	return out
}

func convertMetaSchemaReply(in *domain.MetaSchema) *metaschemav1.MetaSchema {
	if in == nil {
		return nil
	}
	out := &metaschemav1.MetaSchema{
		Id:             in.ID.String(),
		SpaceId:        in.SpaceId,
		SchemaKey:      in.SchemaKey,
		Title:          in.Title,
		Version:        in.Version,
		Properties:     unmarshalMetaSchemaProtoSlice[metaschemav1.PropertyDef](in.Properties),
		Blocks:         unmarshalMetaSchemaProtoSlice[metaschemav1.ContentBlockDef](in.Blocks),
		Kind:           in.Kind,
		InstancePolicy: in.InstancePolicy,
		InstanceList:   in.InstanceList,
		Hint:           in.Hint,
		Backfill:       in.Backfill,
		Questions:      unmarshalMetaSchemaProtoSlice[metaschemav1.QuestionDef](in.Questions),
		OrderedSets:    unmarshalMetaSchemaProtoSlice[metaschemav1.OrderedSet](in.OrderedSets),
		CoverageReview: in.CoverageReview,
		Status:         metaschemav1.MetaSchemaStatus(in.Status),
		CreatedAt:      timestamppb.New(in.CreatedAt),
		UpdatedAt:      timestamppb.New(in.UpdatedAt),
	}
	return out
}
