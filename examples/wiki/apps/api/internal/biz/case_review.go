package biz

import (
	"context"
	"database/sql"
	"errors"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/realtime"
	kerrors "github.com/go-kratos/kratos/v3/errors"
)

// Never accept a replacement request from the reviewer. The payload and
// original writer come exclusively from the immutable inbox record.
func (work *Workspace) pendingCase(ctx context.Context, space, id string) (*queries.PendingCaseRow, error) {
	row, err := ops.SpaceID(space).PendingCase(ctx, work.store.Q(ctx), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kerrors.Conflict("CASE_REVIEW", "这份提案已处理或已撤回，请刷新列表")
	}
	return &row, err
}

// Run on listing, delivery and approval. A changed or dirty draft, revoked
// reference, deleted folder or expired grant must stop a pending proposal.
func (work *Workspace) prepareCase(ctx context.Context, space string, p *queries.PendingCaseRow) (*caseWrite, error) {
	r := &wiki.WriteCaseRequest{}
	if strictSource([]byte(p.Payload), r) != nil || digestJSON(r) != p.PayloadDigest ||
		r.SpaceId != space || r.System != p.Origin || r.CaseId != p.CaseID || r.EventId != p.EventID {
		return nil, Denied()
	}
	row, err := ops.SpaceID(space).ID(p.TokenID).
		FolderID(r.FolderId).Scope(textParam("case:"+r.Action)).ReviewCaseGrant(ctx, work.store.Q(ctx))
	if err != nil {
		return nil, Denied()
	}
	c := &caseWrite{req: r, sum: p.PayloadDigest, folder: row.Folder,
		grant: caseAccess{ID: row.ID, Label: row.Label, CanReview: true}}
	if err := work.prepareWrite(ctx, c, true); err != nil {
		return nil, err
	}
	if c.out.Replayed || c.out.Conflict {
		return nil, kerrors.Conflict("CASE_BASE", "文档已变化或有协作草稿，请先合并，再用新的事件提交")
	}
	// The write checks evidence again at commit under READ COMMITTED.
	_, err = work.caseEvidence(ctx, r, c.out.Id)
	return discardOnError(c, err)
}

// A dismissal is allowed even after the baseline becomes obsolete. In
// either outcome purge unverified text and keep only the decision receipt.
func (work *Workspace) closeProposal(ctx context.Context, space string, p *queries.PendingCaseRow, decision string) error {
	actor := User(ctx).Email
	id, err := ops.SpaceID(space).ID(p.ID).
		Decision(decision).PayloadDigest(p.PayloadDigest).Reviewer(actor).DecideCase(ctx, work.store.Q(ctx))
	if err != nil {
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
		if p.PayloadDigest != req.Tag {
			return kerrors.Conflict("CASE_REVIEW", "待核实内容不一致，请刷新列表")
		}
		if !req.Approve {
			return work.closeProposal(ctx, req.SpaceId, p, "declined")
		}
		a, err := work.prepareCase(ctx, req.SpaceId, p)
		if err != nil {
			return err
		}
		if err := work.commitCase(ctx, a); err != nil {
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
