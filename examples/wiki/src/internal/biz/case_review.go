package biz

import (
	"context"
	"database/sql"
	"errors"

	"example.com/wiki/app/internal/realtime"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	kerrors "github.com/go-kratos/kratos/v3/errors"
)

// Never accept a replacement request from the reviewer. The payload and
// original writer come exclusively from the immutable inbox record.
type pendingCase struct {
	id, writer, origin, key, event, sum, raw string
	submitted                                int64
}

func (work *Workspace) pendingCase(ctx context.Context, space, id string) (*pendingCase, error) {
	p := &pendingCase{}
	err := work.store.One(ctx, gen.QueryPendingCase, space, id).Scan(&p.id, &p.writer, &p.origin, &p.key, &p.event, &p.sum, &p.raw, &p.submitted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kerrors.Conflict("CASE_REVIEW", "这份提案已处理或已撤回，请刷新列表")
	}
	return p, err
}

type caseApproval struct {
	req          *wiki.WriteCaseRequest
	grant        caseAccess
	folder, body string
	out          wiki.WriteCaseResponse
}

func (p *pendingCase) request(space string) (*wiki.WriteCaseRequest, error) {
	r := &wiki.WriteCaseRequest{}
	if strictSource([]byte(p.raw), r) != nil || digest(string(definitionJSON(r))) != p.sum ||
		r.SpaceId != space || r.System != p.origin || r.CaseId != p.key || r.EventId != p.event {
		return nil, Denied()
	}
	return r, nil
}

// Run on listing, delivery and approval. A changed or dirty draft, revoked
// reference, deleted folder or expired grant must stop a pending proposal.
func (work *Workspace) prepareCase(ctx context.Context, space string, p *pendingCase) (*caseApproval, error) {
	req, err := p.request(space)
	if err != nil {
		return nil, err
	}
	a := &caseApproval{req: req, grant: caseAccess{review: true}}
	err = work.store.One(ctx, gen.QueryReviewCaseGrant, p.writer, space, req.FolderId, "case:"+req.Action).
		Scan(&a.grant.id, &a.grant.label, &a.folder)
	if err != nil {
		return nil, Denied()
	}
	if a.body, err = a.grant.caseText(req); err != nil {
		return nil, err
	}
	if err = work.checkCase(ctx, req, p.sum, &a.out); err != nil {
		return nil, err
	}
	if err := work.checkCaseBase(ctx, req, &a.out); err != nil {
		return nil, err
	}
	if a.out.Replayed || a.out.Conflict {
		return nil, kerrors.Conflict("CASE_BASE", "文档已变化或有协作草稿，请先合并，再用新的事件提交")
	}
	if _, err = work.caseEvidence(ctx, req, a.out.Id); err != nil {
		return nil, err
	}
	return a, nil
}

// A dismissal is allowed even after the baseline becomes obsolete. In
// either outcome purge unverified text and keep only the decision receipt.
func (work *Workspace) closeProposal(ctx context.Context, space string, p *pendingCase, decision string) error {
	actor := User(ctx).Email
	var id string
	if err := work.store.One(ctx, gen.QueryDecideCase, decision, actor, space, p.id, p.sum).Scan(&id); err != nil {
		return err
	}
	return work.store.Log(ctx, space, actor, "case."+decision, id)
}

func (work *Workspace) ReviewCase(ctx context.Context, req *wiki.ReviewCaseRequest) (*wiki.ReviewCaseResponse, error) {
	var saved string
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.requireMemberPermission(ctx, req.SpaceId, "space:token"); err != nil {
			return err
		}
		p, err := work.pendingCase(ctx, req.SpaceId, req.Id)
		if err != nil {
			return err
		}
		if p.sum != req.Tag {
			return kerrors.Conflict("CASE_REVIEW", "待核实内容不一致，请刷新列表")
		}
		if !req.Approve {
			return work.closeProposal(ctx, req.SpaceId, p, "declined")
		}
		a, err := work.prepareCase(ctx, req.SpaceId, p)
		if err != nil {
			return err
		}
		if err := work.commitCase(ctx, a.req, a.grant, a.body, p.sum, &a.out); err != nil {
			return err
		}
		saved = a.out.Id
		return work.closeProposal(ctx, req.SpaceId, p, "approved")
	})
	if err != nil {
		return nil, err
	}
	if saved != "" {
		work.live.Notify(ctx, realtime.Key{Space: req.SpaceId, ID: saved})
	}
	return &wiki.ReviewCaseResponse{}, nil
}
