package biz

import (
	"context"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Bound both the response size and the number of fresh lineage checks.
const reviewPageSize = 6

func (work *Workspace) previewCase(ctx context.Context, space, id string) (*wiki.CaseReview, error) {
	p, err := work.pendingCase(ctx, space, id)
	if err != nil {
		return nil, err
	}
	item := &wiki.CaseReview{Id: p.ID, Tag: p.PayloadDigest, SubmittedAt: p.SubmittedAt}
	a, err := work.prepareCase(ctx, space, p)
	if err != nil {
		// Do not expose a revoked quote, grant, ticket or folder name.
		// Only the opaque handle needed to discard the proposal remains.
		item.Stale = true
		return item, ctx.Err()
	}
	item.Proposal, item.Agent, item.Folder = a.req, a.grant.Label, a.folder
	return item, nil
}

func (work *Workspace) ApplyListCaseReviews(ctx context.Context, req *wiki.ListCaseReviewsRequest, out *wiki.ListCaseReviewsResponse) error {
	if err := work.requireMemberPermission(ctx, req.SpaceId, "space:token"); err != nil {
		return err
	}
	ids, err := ops.SpaceID(req.SpaceId).ID(req.AfterId).PendingCases(ctx, work.store.Q(ctx), reviewPageSize+1)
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
			g.reviews[id] = digestJSON(item)
		}
		out.Items = append(out.Items, item)
	}
	return nil
}

// Room changes and folder grant revocation may occur without advancing
// the publication counter. Re-evaluate exactly the records about to leave.
func (work *Workspace) CheckInboxDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	return work.withDeliveryGrant(ctx, func(ctx context.Context, g grant) error {
		if g.reviews == nil {
			return Denied()
		}
		if err := work.requireMemberPermission(ctx, g.space, "space:token"); err != nil {
			return err
		}
		for id, sent := range g.reviews {
			now, err := work.previewCase(ctx, g.space, id)
			if err != nil || digestJSON(now) != sent {
				return Denied()
			}
		}
		return nil
	})
}
