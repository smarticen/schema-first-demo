package biz

import (
	"context"

	gen "example.com/wiki/internal/biz"
	space "example.com/wiki/internal/biz/contracts/space"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
)

func (work *Workspace) MySpaces(ctx context.Context, _ *space.MySpacesRequest) (*space.MySpacesResponse, error) {
	result := &space.MySpacesResponse{}
	email := User(ctx).Email
	if email == "" {
		return nil, LoginRequired()
	}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		result.Spaces, err = collect(readRows(work.store.Q(ctx).SpaceSummaries(ctx, email)), func(record queries.SpaceSummariesRow) (*space.SpaceSummary, error) {
			item := &space.SpaceSummary{}
			item.Id = record.ID
			item.Name = record.Name
			item.Role = record.Role
			item.Members = int32(record.Count)
			item.Updated = record.Latest
			item.Personal = record.Personal
			item.Description = record.Description
			return item, nil
		})
		if err != nil {
			return err
		}
		result.Invitations, err = collect(readRows(work.store.Q(ctx).InvitationsFor(ctx, email)), func(record queries.InvitationsForRow) (*space.SpaceInvitation, error) {
			item := &space.SpaceInvitation{}
			fillInvitation(record, item)
			return item, nil
		})
		if err != nil {
			return err
		}
		ids := make([]string, len(result.Spaces))
		for i, item := range result.Spaces {
			ids[i] = item.Id
		}
		return bindHomeRead(ctx, ids, result.Invitations)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func teamSpace(ctx context.Context, db gen.Statements, id string) error {
	personal, err := db.Q(ctx).IsPersonal(ctx, id)
	if err != nil {
		return err
	}
	if personal {
		return invalid("个人空间须保留本人作为创建者")
	}
	return nil
}
func (work *Workspace) BeforeDeleteSpace(ctx context.Context, id uuid.UUID) (context.Context, error) {
	if err := work.recheck(ctx, id.String()); err != nil {
		return ctx, err
	}
	if err := teamSpace(ctx, work.store, id.String()); err != nil {
		return ctx, err
	}
	role, err := work.Role(ctx, id.String())
	if err != nil || role != "owner" {
		return ctx, Denied()
	}
	return ctx, nil
}
