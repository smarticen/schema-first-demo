package service

import (
	"context"

	sourcev1 "example.com/wiki/api/source/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"github.com/google/uuid"
	"go.einride.tech/aip/fieldbehavior"
	"go.einride.tech/aip/fieldmask"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultSourcePageSize = 20

// SourceService implements sourcev1.SourceServiceServer.
type SourceService struct {
	sourcev1.UnimplementedSourceServiceServer

	uc  domain.SourceActions
	app domain.Application
}

// NewSourceService creates a SourceService.
func NewSourceService(uc domain.SourceActions, app domain.Application) *SourceService {
	return &SourceService{uc: uc, app: app}
}

func (s *SourceService) CreateSource(ctx context.Context, req *sourcev1.CreateSourceRequest) (*sourcev1.Source, error) {
	// Ignore server-owned input without mutating the request used for auditing.
	req = proto.CloneOf(req)
	fieldbehavior.ClearFields(req, annotations.FieldBehavior_OUTPUT_ONLY)
	in := convertSource(req.GetSource())
	var item *domain.Source
	err := s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			if err := s.app.BeforeCreateSource(ctx, in); err != nil {
				return err
			}
		}
		var err error
		item, err = s.uc.CreateSource(ctx, in)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertSourceReply(item), nil
}

func (s *SourceService) GetSource(ctx context.Context, req *sourcev1.GetSourceRequest) (*sourcev1.Source, error) {
	id, err := parseSourceID(req.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.Source
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		var err error
		item, err = s.uc.GetSource(ctx, id)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterGetSource(ctx, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertSourceReply(item), nil
}

func (s *SourceService) ListSources(ctx context.Context, req *sourcev1.ListSourcesRequest) (*sourcev1.SourceSet, error) {
	if req.PageSize <= 0 {
		req.PageSize = defaultSourcePageSize
	}
	opts, token, err := sourceQuery.Options(req, domain.ErrSourceInvalidArgument)
	if err != nil {
		return nil, err
	}
	if scope := req.GetSpaceId(); scope != "" {
		opts = append(opts, aipquery.ListScope("space_id", scope))
	}
	var items []*domain.Source
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		callOpts := opts
		if s.app != nil {
			listOpts := aipquery.ListOptions{Limit: defaultSourcePageSize}
			for _, opt := range opts {
				opt(&listOpts)
			}
			var err error
			ctx, err = s.app.BeforeListSources(ctx, &listOpts)
			if err != nil {
				return err
			}
			callOpts = []aipquery.ListOption{func(o *aipquery.ListOptions) { *o = listOpts }}
		}
		var err error
		items, err = s.uc.ListSources(ctx, callOpts...)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &sourcev1.SourceSet{}
	resp.Sources, resp.NextPageToken = aipquery.Page(req, token, items, convertSourceReply)
	return resp, nil
}

func (s *SourceService) UpdateSource(ctx context.Context, req *sourcev1.UpdateSourceRequest) (*sourcev1.Source, error) {
	in := req.GetSource()
	mask, err := sourceFields.UpdateMask(in, req.GetUpdateMask(), domain.ErrSourceInvalidArgument)
	if err != nil {
		return nil, err
	}
	id, err := parseSourceID(in.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.Source
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.uc.GetSource(ctx, id)
		if err != nil {
			return err
		}
		current := convertSourceReply(stored)
		if !fieldmask.IsFullReplacement(req.GetUpdateMask()) {
			if err := fieldbehavior.ValidateImmutableFieldsNotChanged(current, in, req.GetUpdateMask()); err != nil {
				return domain.ErrSourceInvalidArgument
			}
		}
		// fieldmask.Update(empty) would otherwise apply every populated field.
		if len(mask.Paths) == 0 {
			item = stored
			return nil
		}
		fieldmask.Update(mask, current, in)
		next := convertSource(current)
		if s.app != nil {
			if err := s.app.BeforeUpdateSource(ctx, next); err != nil {
				return err
			}
		}
		item, err = s.uc.UpdateSource(ctx, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return convertSourceReply(item), nil
}

func (s *SourceService) DeleteSource(ctx context.Context, req *sourcev1.DeleteSourceRequest) (*emptypb.Empty, error) {
	id, err := parseSourceID(req.GetId())
	if err != nil {
		return nil, err
	}
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			var err error
			ctx, err = s.app.BeforeDeleteSource(ctx, id)
			if err != nil {
				return err
			}
		}
		if err := s.uc.DeleteSource(ctx, id); err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterDeleteSource(ctx, id); err != nil {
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

func parseSourceID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrSourceInvalidArgument
	}
	return parsed, nil
}

func convertSource(in *sourcev1.Source) *domain.Source {
	if in == nil {
		return nil
	}
	id, _ := uuid.Parse(in.GetId())
	out := &domain.Source{
		ID:         id,
		SpaceId:    in.GetSpaceId(),
		Name:       in.GetName(),
		SourceType: in.GetSourceType(),
		Tags:       in.GetTags(),
		Config:     in.GetConfig(),
		SyncCursor: in.GetSyncCursor(),
	}
	return out
}

func convertSourceReply(in *domain.Source) *sourcev1.Source {
	if in == nil {
		return nil
	}
	out := &sourcev1.Source{
		Id:         in.ID.String(),
		SpaceId:    in.SpaceId,
		Name:       in.Name,
		SourceType: in.SourceType,
		Tags:       in.Tags,
		Config:     in.Config,
		SyncCursor: in.SyncCursor,
		Status:     sourcev1.SourceStatus(in.Status),
		CreatedAt:  timestamppb.New(in.CreatedAt),
		UpdatedAt:  timestamppb.New(in.UpdatedAt),
	}
	return out
}
