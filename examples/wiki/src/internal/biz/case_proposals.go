package biz

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

type caseDecision struct {
	id, writer, sum, state string
}

func (work *Workspace) proposal(ctx context.Context, space, origin, key, event string) (caseDecision, error) {
	var d caseDecision
	err := work.store.One(ctx, gen.QueryCaseProposal, space, origin, key, event).
		Scan(&d.id, &d.writer, &d.sum, &d.state)
	return d, err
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
	case !a.review || a.id != d.writer:
		return false, Denied()
	case sum != d.sum:
		return false, kerrors.Conflict("CASE_EVENT", "此事件已提交核实，变更内容请使用新事件")
	case d.state != "pending" && d.state != "declined":
		return false, Denied()
	}
	*out = wiki.WriteCaseResponse{ReviewId: d.id, Replayed: true, Pending: d.state == "pending", Declined: d.state == "declined"}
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
	err := work.store.Write(ctx, gen.QueryProposeCase, id, req.SpaceId, req.System, req.CaseId, req.EventId, a.id, sum, string(definitionJSON(req)))
	if err != nil {
		return err
	}
	*out = wiki.WriteCaseResponse{ReviewId: id, Pending: true}
	return work.store.Log(ctx, req.SpaceId, "agent/"+a.id, "case.propose", id)
}

func (work *Workspace) verifyCaseProposal(ctx context.Context, space string, a caseAccess, r *caseReceipt) error {
	d, err := work.proposal(ctx, space, r.origin, r.key, r.event)
	if err != nil || !a.review || d.id != r.review || d.writer != a.id || d.sum != r.sum {
		return Denied()
	}
	if r.declined && d.state == "declined" || !r.declined && d.state == "pending" {
		return nil
	}
	return Denied()
}
