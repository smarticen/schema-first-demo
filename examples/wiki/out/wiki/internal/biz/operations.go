package biz

import (
	"context"
	"github.com/google/uuid"
)

func NewApplication(work *Workspace, retrieval *RetrievalUsecase) *Application {
	work.retrieval = retrieval
	return &Application{Workspace: work}
}

type Application struct {
	*Workspace
	live liveRooms
}

func (work *Workspace) CreateSpace(ctx context.Context, item *Space) (*Space, error) {
	return work.CreateOwned(ctx, item)
}
func (work *Workspace) UpdateMetaSchema(ctx context.Context, item *MetaSchema) (*MetaSchema, error) {
	_, keys, err := work.Diff(ctx, item.ID.String(), item.Properties, item.Blocks)
	if err != nil {
		return nil, err
	}
	if len(keys) > 0 {
		return nil, ErrMetaSchemaInvalidArgument
	}
	return work.schemas.UpdateMetaSchema(ctx, item)
}
func (work *Workspace) DeleteMetaSchema(ctx context.Context, id uuid.UUID) error {
	if err := work.Guard(ctx, id.String()); err != nil {
		return err
	}
	return work.schemas.DeleteMetaSchema(ctx, id)
}
func (work *Workspace) DeleteSource(ctx context.Context, id uuid.UUID) error {
	if err := work.CheckSourceRemoval(ctx, id.String()); err != nil {
		return err
	}
	return work.sources.DeleteSource(ctx, id)
}
func (work *Workspace) CreateWikiPage(ctx context.Context, item *WikiPage) (*WikiPage, error) {
	if err := work.CitePage(ctx, item); err != nil {
		return nil, err
	}
	return work.pages.CreateWikiPage(ctx, item)
}
func (work *Workspace) UpdateWikiPage(ctx context.Context, item *WikiPage) (*WikiPage, error) {
	if err := work.CitePage(ctx, item); err != nil {
		return nil, err
	}
	return work.pages.UpdateWikiPage(ctx, item)
}
func VisibleSpaces(ctx context.Context) string { return User(ctx).Email }
