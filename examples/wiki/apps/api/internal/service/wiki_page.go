package service

import (
	"context"
	"encoding/json"

	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"github.com/google/uuid"
	"go.einride.tech/aip/fieldbehavior"
	"go.einride.tech/aip/fieldmask"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultWikiPagePageSize = 20

// WikiService implements wikipagev1.WikiServiceServer.
type WikiService struct {
	wikipagev1.UnimplementedWikiServiceServer

	uc  domain.WikiPageActions
	app domain.Application
}

// NewWikiService creates a WikiService.
func NewWikiService(uc domain.WikiPageActions, app domain.Application) *WikiService {
	return &WikiService{uc: uc, app: app}
}

func (s *WikiService) CreateWikiPage(ctx context.Context, req *wikipagev1.CreateWikiPageRequest) (*wikipagev1.WikiPage, error) {
	// Ignore server-owned input without mutating the request used for auditing.
	req = proto.CloneOf(req)
	fieldbehavior.ClearFields(req, annotations.FieldBehavior_OUTPUT_ONLY)
	in := convertWikiPage(req.GetWikiPage())
	var item *domain.WikiPage
	err := s.uc.InTx(ctx, func(ctx context.Context) error {
		if s.app != nil {
			if err := s.app.BeforeCreateWikiPage(ctx, in); err != nil {
				return err
			}
		}
		var err error
		item, err = s.uc.CreateWikiPage(ctx, in)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertWikiPageReply(item), nil
}

func (s *WikiService) GetWikiPage(ctx context.Context, req *wikipagev1.GetWikiPageRequest) (*wikipagev1.WikiPage, error) {
	id, err := parseWikiPageID(req.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.WikiPage
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		var err error
		item, err = s.uc.GetWikiPage(ctx, id)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterGetWikiPage(ctx, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return convertWikiPageReply(item), nil
}

func (s *WikiService) ListWikiPages(ctx context.Context, req *wikipagev1.ListWikiPagesRequest) (*wikipagev1.WikiPageSet, error) {
	if req.PageSize <= 0 {
		req.PageSize = defaultWikiPagePageSize
	}
	opts, token, err := wiki_pageQuery.Options(req, domain.ErrWikiPageInvalidArgument)
	if err != nil {
		return nil, err
	}
	if scope := req.GetSpaceId(); scope != "" {
		opts = append(opts, aipquery.ListScope("space_id", scope))
	}
	var items []*domain.WikiPage
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		callOpts := opts
		if s.app != nil {
			listOpts := aipquery.ListOptions{Limit: defaultWikiPagePageSize}
			for _, opt := range opts {
				opt(&listOpts)
			}
			var err error
			ctx, err = s.app.BeforeListWikiPages(ctx, &listOpts)
			if err != nil {
				return err
			}
			callOpts = []aipquery.ListOption{func(o *aipquery.ListOptions) { *o = listOpts }}
		}
		var err error
		items, err = s.uc.ListWikiPages(ctx, callOpts...)
		if err != nil {
			return err
		}
		if s.app != nil {
			if err := s.app.AfterListWikiPages(ctx, items); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &wikipagev1.WikiPageSet{}
	resp.WikiPages, resp.NextPageToken = aipquery.Page(req, token, items, convertWikiPageReply)
	return resp, nil
}

func (s *WikiService) UpdateWikiPage(ctx context.Context, req *wikipagev1.UpdateWikiPageRequest) (*wikipagev1.WikiPage, error) {
	in := req.GetWikiPage()
	mask, err := wiki_pageFields.UpdateMask(in, req.GetUpdateMask(), domain.ErrWikiPageInvalidArgument)
	if err != nil {
		return nil, err
	}
	id, err := parseWikiPageID(in.GetId())
	if err != nil {
		return nil, err
	}
	var item *domain.WikiPage
	err = s.uc.InTx(ctx, func(ctx context.Context) error {
		stored, err := s.uc.GetWikiPage(ctx, id)
		if err != nil {
			return err
		}
		current := convertWikiPageReply(stored)
		if !fieldmask.IsFullReplacement(req.GetUpdateMask()) {
			if err := fieldbehavior.ValidateImmutableFieldsNotChanged(current, in, req.GetUpdateMask()); err != nil {
				return domain.ErrWikiPageInvalidArgument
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
		next := convertWikiPage(current)
		if s.app != nil {
			if err := s.app.BeforeUpdateWikiPage(ctx, next); err != nil {
				return err
			}
		}
		item, err = s.uc.UpdateWikiPage(ctx, next)
		return err
	})
	if err != nil {
		return nil, err
	}
	return convertWikiPageReply(item), nil
}

func (s *WikiService) DeleteWikiPage(ctx context.Context, req *wikipagev1.DeleteWikiPageRequest) (*emptypb.Empty, error) {
	id, err := parseWikiPageID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := s.uc.DeleteWikiPage(ctx, id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseWikiPageID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, domain.ErrWikiPageInvalidArgument
	}
	return parsed, nil
}

func marshalWikiPageProtoMsg(m proto.Message) json.RawMessage {
	if m == nil || !m.ProtoReflect().IsValid() {
		return json.RawMessage("{}")
	}
	b, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

func marshalWikiPageProtoSlice[T proto.Message](items []T) json.RawMessage {
	if len(items) == 0 {
		return json.RawMessage("[]")
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		out = append(out, marshalWikiPageProtoMsg(item))
	}
	b, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

func unmarshalWikiPageProtoSlice[T any, PT interface {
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

func convertWikiPage(in *wikipagev1.WikiPage) *domain.WikiPage {
	if in == nil {
		return nil
	}
	id, _ := uuid.Parse(in.GetId())
	out := &domain.WikiPage{
		ID:             id,
		SpaceId:        in.GetSpaceId(),
		PageKey:        in.GetPageKey(),
		Title:          in.GetTitle(),
		Summary:        in.GetSummary(),
		MarkdownBody:   in.GetMarkdownBody(),
		Version:        in.GetVersion(),
		SourceRefs:     in.GetSourceRefs(),
		SchemaId:       in.GetSchemaId(),
		Attributes:     in.GetAttributes(),
		Entries:        marshalWikiPageProtoSlice(in.GetEntries()),
		Archived:       in.GetArchived(),
		IdentityKey:    in.GetIdentityKey(),
		Quality:        in.GetQuality(),
		Comparisons:    in.GetComparisons(),
		AttributeFacts: marshalWikiPageProtoSlice(in.GetAttributeFacts()),
		TopicId:        in.GetTopicId(),
	}
	return out
}

func convertWikiPageReply(in *domain.WikiPage) *wikipagev1.WikiPage {
	if in == nil {
		return nil
	}
	out := &wikipagev1.WikiPage{
		Id:             in.ID.String(),
		SpaceId:        in.SpaceId,
		PageKey:        in.PageKey,
		Title:          in.Title,
		Summary:        in.Summary,
		MarkdownBody:   in.MarkdownBody,
		Version:        in.Version,
		SourceRefs:     in.SourceRefs,
		SchemaId:       in.SchemaId,
		Attributes:     in.Attributes,
		Entries:        unmarshalWikiPageProtoSlice[wikipagev1.KnowledgeEntry](in.Entries),
		Archived:       in.Archived,
		IdentityKey:    in.IdentityKey,
		Quality:        in.Quality,
		Comparisons:    in.Comparisons,
		AttributeFacts: unmarshalWikiPageProtoSlice[wikipagev1.AttributeFact](in.AttributeFacts),
		TopicId:        in.TopicId,
		Status:         wikipagev1.WikiPageStatus(in.Status),
		CreatedAt:      timestamppb.New(in.CreatedAt),
		UpdatedAt:      timestamppb.New(in.UpdatedAt),
	}
	return out
}
