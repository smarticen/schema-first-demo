package biz

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	"example.com/wiki/internal/document"
	"example.com/wiki/internal/realtime"
	kerrors "github.com/go-kratos/kratos/v3/errors"
)

func (data *State) UpdateBlocks(ctx context.Context, change Mutation, body string, replace bool) error {
	r, _, err := data.loadReplica(ctx, change.ID)
	if err != nil {
		return err
	}
	if replace {
		change.Payload = r.Replace(body)
	} else {
		change.Payload = r.Append("\n" + body)
	}
	return data.importDocument(ctx, change)
}

func (a caseAccess) caseText(req *wiki.WriteCaseRequest) (string, error) {
	if !a.CanReview && !req.Confirmed {
		return "", invalid("仅受托业务系统可提交已核实的方案")
	}
	if strings.TrimSpace(req.Solution) == "" || len(req.Evidence) == 0 ||
		slices.ContainsFunc(req.Evidence, func(x string) bool { return strings.TrimSpace(x) == "" }) {
		return "", invalid("请填写解决方案并附原始证据")
	}
	if strings.TrimSpace(req.System) == "" || strings.TrimSpace(req.CaseId) == "" || strings.TrimSpace(req.EventId) == "" {
		return "", invalid("缺少案例或事件标识")
	}
	var text []string
	if req.Context != "" {
		text = append(text, "## 问题背景", req.Context)
	}
	text = append(text, "## 解决方案", req.Solution, "## 原始证据", strings.Join(req.Evidence, "\n"))
	return strings.Join(text, "\n\n"), nil
}

// Keep the writer, canonical request digest and draft baseline together.
type caseWrite struct {
	req               *wiki.WriteCaseRequest
	grant             caseAccess
	sum, body, folder string
	out               wiki.WriteCaseResponse
}

func (work *Workspace) WriteCase(ctx context.Context, req *wiki.WriteCaseRequest) (*wiki.WriteCaseResponse, error) {
	g, _ := ctx.Value(grantKey{}).(grant)
	c := caseWrite{req: req, sum: digestJSON(req)}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		c.grant, err = work.caseAccess(ctx, g.caseTokenDigest, req.SpaceId, req.FolderId, req.Action)
		if err != nil {
			return err
		}
		if err := work.prepareWrite(ctx, &c, false); err != nil || c.out.Replayed || c.out.Conflict {
			return err
		}
		if c.grant.CanReview {
			return work.proposeCase(ctx, &c)
		}
		return work.commitCase(ctx, &c)
	})
	if err != nil {
		return &c.out, err
	}
	if g.receipt != nil {
		*g.receipt = caseReceipt{WriteCaseResponse: c.out, sum: c.sum,
			origin: req.System, key: req.CaseId, event: req.EventId, folder: req.FolderId, action: req.Action}
	}
	if !c.out.Replayed && !c.out.Conflict && c.out.ReviewId == "" {
		work.live.Notify(ctx, realtime.Key{Space: req.SpaceId, ID: c.out.Id})
	}
	return &c.out, nil
}

// A submission may replay a committed event or an earlier proposal.
// An approval must still be a new write against a clean, matching draft.
func (work *Workspace) prepareWrite(ctx context.Context, c *caseWrite, approving bool) error {
	var err error
	if c.body, err = c.grant.caseText(c.req); err != nil {
		return err
	}
	if err = work.checkCase(ctx, c); err != nil {
		return err
	}
	if !approving {
		if c.out.Replayed {
			return nil
		}
		if err = work.proposedEvent(ctx, c); err != nil || c.out.Replayed {
			return err
		}
	}
	return work.checkCaseBase(ctx, c.req, &c.out)
}

// Both paths have checked the current grant, event and baseline in this
// transaction. The proposal itself never creates a library revision.
func (work *Workspace) commitCase(ctx context.Context, c *caseWrite) error {
	req, out := c.req, &c.out
	if err := work.applyCase(ctx, c); err != nil {
		return err
	}
	snap, err := work.Read(ctx, req.SpaceId, out.Id, "")
	if err != nil {
		return err
	}
	out.Version = snap.Cursor
	err = ops.SpaceID(req.SpaceId).Origin(req.System).
		CaseID(req.CaseId).Cursor(out.Version).EventID(req.EventId).
		PayloadDigest(c.sum).TokenID(c.grant.ID).AddCaseEvent(ctx, work.store.Q(ctx))
	if err != nil {
		return err
	}
	return work.store.Log(ctx, req.SpaceId, "agent/"+c.grant.ID, "case."+req.Action, out.Id+"@"+out.Version)
}

// Check the current folder and source before looking up any earlier event.
// A new create has no document yet. A deleted document may have a receipt.
func (work *Workspace) caseTarget(ctx context.Context, space, origin, key, folder, action string) (string, string, error) {
	row, err := ops.SpaceID(space).Origin(origin).CaseDocument(ctx, work.store.Q(ctx), key)
	if errors.Is(err, sql.ErrNoRows) {
		if action == "create" {
			return "", "", nil
		}
		return "", "", domain.ErrSourceNotFound
	}
	if err != nil {
		return "", "", err
	}
	if row.Parent != folder {
		return "", "", Denied()
	}
	return row.ItemID, row.SyncCursor, work.checkSourceAccess(ctx, space, row.ItemID)
}

// Subsequent human edits only affect the baseline for a new mutation.
// Replaying a recorded event cannot overwrite the draft.
func (work *Workspace) checkCase(ctx context.Context, c *caseWrite) error {
	req, out := c.req, &c.out
	id, version, err := work.caseTarget(ctx, req.SpaceId, req.System, req.CaseId, req.FolderId, req.Action)
	if err != nil {
		return err
	}
	out.Id, out.Version = id, version
	if id == "" {
		return nil
	}
	event, err := ops.SpaceID(req.SpaceId).Origin(req.System).
		CaseID(req.CaseId).EventID(req.EventId).CaseEvent(ctx, work.store.Q(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	out.Version = event.Cursor
	if event.PayloadDigest != c.sum {
		return kerrors.Conflict("CASE_EVENT", "事件标识已用于另一份提交")
	}
	out.Replayed = true
	return nil
}

func (work *Workspace) checkCaseBase(ctx context.Context, req *wiki.WriteCaseRequest, out *wiki.WriteCaseResponse) error {
	if out.Id == "" && req.Action == "create" && req.BaseVersion == "" {
		return nil
	}
	if out.Version == "" {
		// The business identifier is a permanent tombstone. Only the receipt
		// of a previously accepted event can be retrieved after deletion.
		return domain.ErrSourceNotFound
	}
	if req.Action == "create" || req.BaseVersion != out.Version {
		out.Conflict = true
		return nil
	}
	d, err := work.store.documentDraft(ctx, realtime.Key{Space: req.SpaceId, ID: out.Id})
	if err != nil {
		return err
	}
	out.Conflict = d.dirty || d.version != req.BaseVersion
	return nil
}

func (work *Workspace) applyCase(ctx context.Context, c *caseWrite) error {
	req, out := c.req, &c.out
	basis, err := work.caseEvidence(ctx, req, out.Id)
	if err != nil {
		return err
	}
	if req.Action != "create" {
		change := Mutation{Space: req.SpaceId, ID: out.Id, Key: "case/" + digest(req.EventId), basis: basis}
		return work.store.UpdateBlocks(ctx, change, c.body, req.Action == "update")
	}
	item := LibraryItem{Title: req.Title, Author: "Agent · " + c.grant.Label, creator: c.grant.principalID(), Kind: "doc", Parent: req.FolderId, basis: basis}
	id, err := work.SaveItem(ctx, req.SpaceId, item, false, document.New().Append(c.body))
	if err != nil {
		return err
	}
	out.Id = id
	return ops.SpaceID(req.SpaceId).Origin(req.System).
		CaseID(req.CaseId).ItemID(id).NewCase(ctx, work.store.Q(ctx))
}
