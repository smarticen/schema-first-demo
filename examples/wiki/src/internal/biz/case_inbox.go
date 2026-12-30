package biz

import (
	"context"
	"database/sql"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Bound both the response size and the number of fresh lineage checks.
const reviewPageSize = 6

func (work *Workspace) inboxPage(ctx context.Context, space, after string) ([]string, error) {
	var ids []string
	err := each(ctx, work.store, gen.QueryPendingCases, func(row *sql.Rows) error {
		var id string
		if err := row.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}, space, after, reviewPageSize+1)
	return ids, err
}

func (work *Workspace) previewCase(ctx context.Context, space, id string) (*wiki.CaseReview, error) {
	p, err := work.pendingCase(ctx, space, id)
	if err != nil {
		return nil, err
	}
	item := &wiki.CaseReview{Id: p.id, Tag: p.sum, SubmittedAt: p.submitted}
	a, err := work.prepareCase(ctx, space, p)
	if err != nil {
		// Do not expose a revoked quote, grant, ticket or folder name.
		// Only the opaque handle needed to discard the proposal remains.
		item.Stale = true
		return item, ctx.Err()
	}
	item.Proposal, item.Agent, item.Folder = a.req, a.grant.label, a.folder
	return item, nil
}

func (work *Workspace) ListCaseReviews(ctx context.Context, req *wiki.ListCaseReviewsRequest) (*wiki.ListCaseReviewsResponse, error) {
	out := &wiki.ListCaseReviewsResponse{}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.requireMemberPermission(ctx, req.SpaceId, "space:token"); err != nil {
			return err
		}
		ids, err := work.inboxPage(ctx, req.SpaceId, req.AfterId)
		if err != nil {
			return err
		}
		if len(ids) > reviewPageSize {
			ids = ids[:reviewPageSize]
			out.NextId = ids[len(ids)-1]
		}
		g, _ := ctx.Value(grantKey{}).(grant)
		for _, id := range ids {
			item, err := work.previewCase(ctx, req.SpaceId, id)
			if err != nil {
				return err
			}
			if g.reviews != nil {
				g.reviews[id] = digest(string(definitionJSON(item)))
			}
			out.Items = append(out.Items, item)
		}
		return nil
	})
	return out, err
}

// Room changes and folder grant revocation may occur without advancing
// the publication counter. Re-evaluate exactly the records about to leave.
func (work *Workspace) checkInboxDelivery(ctx context.Context, g grant) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if g.reviews == nil {
			return Denied()
		}
		if err := work.requireMemberPermission(ctx, g.space, "space:token"); err != nil {
			return err
		}
		for id, sent := range g.reviews {
			now, err := work.previewCase(ctx, g.space, id)
			if err != nil || digest(string(definitionJSON(now))) != sent {
				return Denied()
			}
		}
		return nil
	})
}
