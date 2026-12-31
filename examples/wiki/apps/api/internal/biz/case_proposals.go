package biz

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

func (work *Workspace) proposal(ctx context.Context, space, origin, key, event string) (queries.CaseProposalRow, error) {
	return ops.SpaceID(space).Origin(origin).CaseID(key).EventID(event).CaseProposal(ctx, work.store.Q(ctx))
}

// Once proposed, the same event cannot switch to the business-system path.
// A replay of an approved event is handled by checkCase before this lookup.
func (work *Workspace) proposedEvent(ctx context.Context, c *caseWrite) error {
	req, a := c.req, c.grant
	d, err := work.proposal(ctx, req.SpaceId, req.System, req.CaseId, req.EventId)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case !a.CanReview || a.ID != d.TokenID:
		return Denied()
	case c.sum != d.PayloadDigest:
		return kerrors.Conflict("CASE_EVENT", "此事件已提交核实，变更内容请使用新事件")
	case d.Decision != "pending" && d.Decision != "declined":
		return Denied()
	}
	c.out = wiki.WriteCaseResponse{ReviewId: d.ID, Replayed: true, Pending: d.Decision == "pending", Declined: d.Decision == "declined"}
	return nil
}

func (work *Workspace) proposeCase(ctx context.Context, c *caseWrite) error {
	req, a := c.req, c.grant
	if req.Action == "create" && strings.TrimSpace(req.Title) == "" {
		return invalid("请为新案例填写标题")
	}
	if _, err := work.caseEvidence(ctx, req, c.out.Id); err != nil {
		return err
	}
	id := uuid.NewString()
	err := work.store.Q(ctx).ProposeCase(ctx, queries.ProposeCaseParams{
		ID:            id,
		SpaceID:       req.SpaceId,
		Origin:        req.System,
		CaseID:        req.CaseId,
		EventID:       req.EventId,
		TokenID:       a.ID,
		PayloadDigest: c.sum,
		Payload:       definitionText(req),
	})
	if err != nil {
		return err
	}
	c.out = wiki.WriteCaseResponse{ReviewId: id, Pending: true}
	return work.store.Log(ctx, req.SpaceId, "agent/"+a.ID, "case.propose", id)
}

func (work *Workspace) verifyCaseProposal(ctx context.Context, space string, a caseAccess, r *caseReceipt) error {
	d, err := work.proposal(ctx, space, r.origin, r.key, r.event)
	return requireAccess(err == nil && a.CanReview && d.ID == r.ReviewId && d.TokenID == a.ID &&
		d.PayloadDigest == r.sum && d.Decision == lo.Ternary(r.Declined, "declined", "pending"))
}
