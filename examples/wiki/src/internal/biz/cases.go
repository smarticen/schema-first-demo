package biz

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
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
	if !a.review && !req.Confirmed {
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

// Replay checks the current folder before acknowledging an earlier event.
// An append also requires the current revision, so an agent can never assume
// that a human correction it has not seen is compatible with its addition.
func (work *Workspace) WriteCase(ctx context.Context, req *wiki.WriteCaseRequest) (*wiki.WriteCaseResponse, error) {
	out := &wiki.WriteCaseResponse{}
	sum := digest(string(definitionJSON(req)))
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		access, err := work.caseAccess(ctx, req.SpaceId, req.FolderId, req.Action)
		if err != nil {
			return err
		}
		body, err := access.caseText(req)
		if err != nil {
			return err
		}
		if err := work.checkCase(ctx, req, sum, out); err != nil || out.Replayed {
			return err
		}
		seen, err := work.proposedEvent(ctx, req, access, sum, out)
		if err != nil || seen {
			return err
		}
		if err := work.checkCaseBase(ctx, req, out); err != nil || out.Conflict {
			return err
		}
		if access.review {
			return work.proposeCase(ctx, req, access, sum, out)
		}
		return work.commitCase(ctx, req, access, body, sum, out)
	})
	if err == nil {
		work.completeCaseRequest(ctx, req, out, sum)
	}
	return out, err
}

// Both paths have checked the current grant, event and baseline in this
// transaction. The proposal itself never creates a library revision.
func (work *Workspace) commitCase(ctx context.Context, req *wiki.WriteCaseRequest, access caseAccess, body, sum string, out *wiki.WriteCaseResponse) error {
	if err := work.applyCase(ctx, req, access, body, out); err != nil {
		return err
	}
	snap, err := work.Read(ctx, req.SpaceId, out.Id, "")
	if err != nil {
		return err
	}
	out.Version = snap.Cursor
	err = work.store.Q(ctx).AddCaseEvent(ctx, queries.AddCaseEventParams{
		SpaceID:       req.SpaceId,
		Origin:        req.System,
		CaseID:        req.CaseId,
		EventID:       req.EventId,
		PayloadDigest: sum,
		Cursor:        out.Version,
		TokenID:       access.id,
	})
	if err != nil {
		return err
	}
	return work.store.Log(ctx, req.SpaceId, "agent/"+access.id, "case."+req.Action, out.Id+"@"+out.Version)
}

func (work *Workspace) completeCaseRequest(ctx context.Context, req *wiki.WriteCaseRequest, out *wiki.WriteCaseResponse, sum string) {
	if receipt, ok := ctx.Value(caseReceiptKey{}).(*caseReceipt); ok {
		*receipt = caseReceipt{
			id: out.Id, version: out.Version, sum: sum, conflict: out.Conflict,
			review: out.ReviewId, declined: out.Declined,
			origin: req.System, key: req.CaseId, event: req.EventId, folder: req.FolderId, action: req.Action,
		}
	}
	if !out.Replayed && !out.Conflict && out.ReviewId == "" {
		work.live.Notify(ctx, realtime.Key{Space: req.SpaceId, ID: out.Id})
	}
}

// Check the current folder and source before looking up any earlier event.
// A new create has no document yet. A deleted document may have a receipt.
func (work *Workspace) caseTarget(ctx context.Context, space, origin, key, folder, action string) (string, string, error) {
	row, err := ops.SpaceID(space).Origin(origin).CaseDocument(ctx, work.store.Q(ctx), key)
	if errors.Is(err, sql.ErrNoRows) {
		if action == "create" {
			return "", "", nil
		}
		return "", "", gen.ErrSourceNotFound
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
func (work *Workspace) checkCase(ctx context.Context, req *wiki.WriteCaseRequest, sum string, out *wiki.WriteCaseResponse) error {
	id, version, err := work.caseTarget(ctx, req.SpaceId, req.System, req.CaseId, req.FolderId, req.Action)
	if err != nil {
		return err
	}
	out.Id, out.Version = id, version
	if id == "" {
		return nil
	}
	event, err := work.store.Q(ctx).CaseEvent(ctx, queries.CaseEventParams{
		SpaceID: req.SpaceId,
		Origin:  req.System,
		CaseID:  req.CaseId,
		EventID: req.EventId,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	out.Version = event.Cursor
	if event.PayloadDigest != sum {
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
		return gen.ErrSourceNotFound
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

func (work *Workspace) applyCase(ctx context.Context, req *wiki.WriteCaseRequest, a caseAccess, text string, out *wiki.WriteCaseResponse) error {
	basis, err := work.caseEvidence(ctx, req, out.Id)
	if err != nil {
		return err
	}
	if req.Action != "create" {
		change := Mutation{Space: req.SpaceId, ID: out.Id, Key: "case/" + digest(req.EventId), basis: basis}
		return work.store.UpdateBlocks(ctx, change, text, req.Action == "update")
	}
	item := LibraryItem{Title: req.Title, Author: "Agent · " + a.label, creator: a.principalID(), Kind: "doc", Parent: req.FolderId, basis: basis}
	id, err := work.SaveItem(ctx, req.SpaceId, item, false, document.New().Append(text))
	if err != nil {
		return err
	}
	out.Id = id
	return work.store.Q(ctx).NewCase(ctx, queries.NewCaseParams{
		SpaceID: req.SpaceId,
		Origin:  req.System,
		CaseID:  req.CaseId,
		ItemID:  id,
	})
}
