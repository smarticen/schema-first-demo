package biz

import (
	"context"
	"database/sql"

	gen "example.com/wiki/internal/biz"
	space "example.com/wiki/internal/biz/contracts/space"
	"github.com/google/uuid"
)

func (work *Workspace) MySpaces(ctx context.Context, _ *space.MySpacesRequest) (*space.MySpacesResponse, error) {
	result := &space.MySpacesResponse{}
	email := User(ctx).Email
	if email == "" {
		return nil, LoginRequired()
	}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		err := each(ctx, work.store, gen.QuerySpaceSummaries, func(row *sql.Rows) error {
			item := &space.SpaceSummary{}
			if err := row.Scan(&item.Id, &item.Name, &item.Role, &item.Members, &item.Updated, &item.Personal, &item.Description); err != nil {
				return err
			}
			result.Spaces = append(result.Spaces, item)
			return nil
		}, email)
		if err != nil {
			return err
		}
		err = each(ctx, work.store, gen.QueryInvitationsFor, func(row *sql.Rows) error {
			item := &space.SpaceInvitation{}
			if err := scanInvitation(row, item); err != nil {
				return err
			}
			result.Invitations = append(result.Invitations, item)
			return nil
		}, email)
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
	var personal bool
	if err := db.One(ctx, gen.QueryIsPersonal, id).Scan(&personal); err != nil {
		return err
	}
	if personal {
		return invalid("个人空间须保留本人作为创建者")
	}
	return nil
}
func (work *Workspace) DeleteSpace(ctx context.Context, id uuid.UUID) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.recheck(ctx, id.String()); err != nil {
			return err
		}
		if err := teamSpace(ctx, work.store, id.String()); err != nil {
			return err
		}
		role, err := work.Role(ctx, id.String())
		if err != nil || role != "owner" {
			return Denied()
		}
		return work.spaces.DeleteSpace(ctx, id)
	})
}
