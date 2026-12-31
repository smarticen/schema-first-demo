package biz

import (
	"context"

	"example.com/wiki/internal/domain"
	space "example.com/wiki/internal/domain/contracts/space"
	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

func (work *Workspace) MySpaces(ctx context.Context, _ *space.MySpacesRequest) (*space.MySpacesResponse, error) {
	result := &space.MySpacesResponse{}
	email := User(ctx).Email
	if email == "" {
		return nil, LoginRequired()
	}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		result.Spaces, err = collect(readRows(work.store.Q(ctx).SpaceSummaries(ctx, email)), ops.ProjectSpaceSummaries)
		if err != nil {
			return err
		}
		result.Invitations, err = collect(readRows(work.store.Q(ctx).InvitationsFor(ctx, email)), ops.ProjectInvitationsFor)
		if err != nil {
			return err
		}
		ids := lo.Map(result.Spaces, func(item *space.SpaceSummary, _ int) string { return item.Id })
		return bindHomeRead(ctx, ids, result.Invitations)
	})
	return discardOnError(result, err)
}
func teamSpace(ctx context.Context, db domain.Statements, id string) error {
	personal, err := db.Q(ctx).IsPersonal(ctx, id)
	if err == nil && personal {
		return invalid("个人空间须保留本人作为创建者")
	}
	return err
}
func (work *Workspace) BeforeDeleteSpace(ctx context.Context, id uuid.UUID) (context.Context, error) {
	if err := work.recheck(ctx, id.String()); err != nil {
		return ctx, err
	}
	if err := teamSpace(ctx, work.store, id.String()); err != nil {
		return ctx, err
	}
	role, err := work.Role(ctx, id.String())
	return ctx, requireAccess(err == nil && role == "owner")
}
