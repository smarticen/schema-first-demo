package biz

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

func (work *Workspace) proposal(ctx context.Context, space, origin, key, event string) (queries.CaseProposalRow, error) {
	return work.store.Q(ctx).CaseProposal(ctx, queries.CaseProposalParams{
		SpaceID: space,
		Origin:  origin,
		CaseID:  key,
		EventID: event,
	})
}

// Once proposed, the same event cannot switch to the business-system path.
// A replay of an approved event is handled by checkCase before this lookup.
func (work *Workspace) proposedEvent(ctx context.Context, req *wiki.WriteCaseRequest, a caseAccess, sum string, out *wiki.WriteCaseResponse) (bool, error) {
	d, err := work.proposal(ctx, req.SpaceId, req.System, req.CaseId, req.EventId)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	case !a.review || a.id != d.TokenID:
		return false, Denied()
	case sum != d.PayloadDigest:
		return false, kerrors.Conflict("CASE_EVENT", "此事件已提交核实，变更内容请使用新事件")
	case d.Decision != "pending" && d.Decision != "declined":
		return false, Denied()
	}
	*out = wiki.WriteCaseResponse{ReviewId: d.ID, Replayed: true, Pending: d.Decision == "pending", Declined: d.Decision == "declined"}
	return true, nil
}

func (work *Workspace) proposeCase(ctx context.Context, req *wiki.WriteCaseRequest, a caseAccess, sum string, out *wiki.WriteCaseResponse) error {
	if req.Action == "create" && strings.TrimSpace(req.Title) == "" {
		return invalid("请为新案例填写标题")
	}
	if _, err := work.caseEvidence(ctx, req, out.Id); err != nil {
		return err
	}
	id := uuid.NewString()
	err := work.store.Q(ctx).ProposeCase(ctx, queries.ProposeCaseParams{
		ID:            id,
		SpaceID:       req.SpaceId,
		Origin:        req.System,
		CaseID:        req.CaseId,
		EventID:       req.EventId,
		TokenID:       a.id,
		PayloadDigest: sum,
		Payload:       string(definitionJSON(req)),
	})
	if err != nil {
		return err
	}
	*out = wiki.WriteCaseResponse{ReviewId: id, Pending: true}
	return work.store.Log(ctx, req.SpaceId, "agent/"+a.id, "case.propose", id)
}

func (work *Workspace) verifyCaseProposal(ctx context.Context, space string, a caseAccess, r *caseReceipt) error {
	d, err := work.proposal(ctx, space, r.origin, r.key, r.event)
	if err != nil || !a.review || d.ID != r.review || d.TokenID != a.id || d.PayloadDigest != r.sum {
		return Denied()
	}
	if r.declined && d.Decision == "declined" || !r.declined && d.Decision == "pending" {
		return nil
	}
	return Denied()
}
