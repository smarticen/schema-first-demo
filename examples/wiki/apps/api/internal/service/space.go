package service

import (
	"context"

	spacev1 "example.com/wiki/api/space/v1"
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

const defaultSpacePageSize = 20

// SpaceService implements spacev1.SpaceServiceServer.
type SpaceService struct {
	spacev1.UnimplementedSpaceServiceServer

	uc  domain.SpaceActions
	app domain.Application
}

// NewSpaceService creates a SpaceService.
func NewSpaceService(uc domain.SpaceActions, app domain.Application) *SpaceService {
	return &SpaceService{uc: uc, app: app}
}

func (s *SpaceService) CreateSpace(ctx context.Context, req *spacev1.CreateSpaceRequest) (*spacev1.Space, error) {
	// Ignore server-owned input without mutating the request used for auditing.
	req = proto.CloneOf(req)
	fieldbehavior.ClearFields(req, annotations.FieldBehavior_OUTPUT_ONLY)
	in := convertSpace(req.GetSpace())
	var item *domain.Space
	err := s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			if err := s.app.BeforeCreateSpace(ctx, in); err != nil {
				return err
			}
		}
		var err error
		item, err = s.uc.CreateSpace(ctx, in)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterCreateSpace(ctx, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertSpaceReply(item), nil
}

func (s *SpaceService) GetSpace(ctx context.Context, req *spacev1.GetSpaceRequest) (*spacev1.Space, error) {
	id, err := parseSpaceID(req.GetId())
	if err != nil {
		return nil, err
	}
	item, err := s.uc.GetSpace(ctx, id)
	if err != nil {
		return nil, err
	}
	return convertSpaceReply(item), nil
}

func (s *SpaceService) ListSpaces(ctx context.Context, req *spacev1.ListSpacesRequest) (*spacev1.SpaceSet, error) {
	if req.PageSize <= 0 {
		req.PageSize = defaultSpacePageSize
	}
	opts, token, err := spaceQuery.Options(req, domain.ErrSpaceInvalidArgument)
	if err != nil {
		return nil, err
	}
	var items []*domain.Space
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		callOpts := opts
		if s.app != nil {
			listOpts := aipquery.ListOptions{Limit: defaultSpacePageSize}
			for _, opt := range opts {
				opt(&listOpts)
			}
			var err error
			ctx, err = s.app.BeforeListSpaces(ctx, &listOpts)
			if err != nil {
				return err
			}
			callOpts = []aipquery.ListOption{func(o *aipquery.ListOptions) { *o = listOpts }}
		}
		var err error
		items, err = s.uc.ListSpaces(ctx, callOpts...)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterListSpaces(ctx, items); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &spacev1.SpaceSet{}
	resp.Spaces, resp.NextPageToken = aipquery.Page(req, token, items, convertSpaceReply)
	return resp, nil
}

func (s *SpaceService) UpdateSpace(ctx context.Context, req *spacev1.UpdateSpaceRequest) (*spacev1.Space, error) {
	in := req.GetSpace()
	mask, err := spaceFields.UpdateMask(in, req.GetUpdateMask(), domain.ErrSpaceInvalidArgument)
	if err != nil {
		return nil, err
	}
	id, err := parseSpaceID(in.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.Space
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.uc.GetSpace(ctx, id)
		if err != nil {
			return err
		}
		current := convertSpaceReply(stored)
		if !fieldmask.IsFullReplacement(req.GetUpdateMask()) {
			if err := fieldbehavior.ValidateImmutableFieldsNotChanged(current, in, req.GetUpdateMask()); err != nil {
				return domain.ErrSpaceInvalidArgument
			}
		}
		// fieldmask.Update(empty) would otherwise apply every populated field.
		if len(mask.Paths) == 0 {
			item = stored
			return nil
		}
		fieldmask.Update(mask, current, in)
		if v := in.GetVersion(); v > 0 {
			current.Version = v
		}
		next := convertSpace(current)
		if s.app != nil {
			if err := s.app.BeforeUpdateSpace(ctx, next); err != nil {
				return err
			}
		}
		item, err = s.uc.UpdateSpace(ctx, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return convertSpaceReply(item), nil
}

func (s *SpaceService) DeleteSpace(ctx context.Context, req *spacev1.DeleteSpaceRequest) (*emptypb.Empty, error) {
	id, err := parseSpaceID(req.GetId())
	if err != nil {
		return nil, err
	}
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			var err error
			ctx, err = s.app.BeforeDeleteSpace(ctx, id)
			if err != nil {
				return err
			}
		}
		if err := s.uc.DeleteSpace(ctx, id); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseSpaceID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrSpaceInvalidArgument
	}
	return parsed, nil
}

func ptrSpace[T any](v T) *T {
	return &v
}

func convertSpace(in *spacev1.Space) *domain.Space {
	if in == nil {
		return nil
	}
	id, _ := uuid.Parse(in.GetId())
	out := &domain.Space{
		ID:              id,
		Slug:            in.GetSlug(),
		Name:            in.GetName(),
		Description:     in.GetDescription(),
		RefreshSchedule: in.GetRefreshSchedule(),
		Version:         in.GetVersion(),
	}
	return out
}

func convertSpaceReply(in *domain.Space) *spacev1.Space {
	if in == nil {
		return nil
	}
	out := &spacev1.Space{
		Id:              in.ID.String(),
		Slug:            in.Slug,
		Name:            in.Name,
		Description:     ptrSpace(in.Description),
		RefreshSchedule: in.RefreshSchedule,
		Version:         in.Version,
		Status:          spacev1.SpaceStatus(in.Status),
		CreatedAt:       timestamppb.New(in.CreatedAt),
		UpdatedAt:       timestamppb.New(in.UpdatedAt),
	}
	return out
}
