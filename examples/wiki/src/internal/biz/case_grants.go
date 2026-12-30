package biz

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
	"google.golang.org/protobuf/reflect/protoreflect"

	"example.com/wiki/gen/wikirules"
	space "example.com/wiki/internal/biz/contracts/space"
)

type caseKey struct{}
type caseAccess struct {
	id, label string
	review    bool
}

func (a caseAccess) principalID() string { return "case/" + a.id }

func (work *Workspace) issueGrant(ctx context.Context, req *space.IssueAgentTokenRequest) (string, string, error) {
	if req.FolderId == "" {
		return work.Issue(ctx, req.SpaceId, req.Label, req.Scopes)
	}
	if strings.TrimSpace(req.Label) == "" || len(req.Scopes) == 0 {
		return "", "", invalid("请指定凭证名称和操作范围")
	}
	if !validCaseScopes(req.Scopes) {
		return "", "", invalid("请选择案例操作，目录写入与只读访问请分别授权")
	}
	id, token := uuid.NewString(), "wiki_"+rand.Text()
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkRequestPermission(ctx, req.SpaceId, "space:token"); err != nil {
			return err
		}
		ok, err := ops.SpaceID(req.SpaceId).ValidFolder(ctx, work.store.Q(ctx), req.FolderId)
		if err != nil {
			return err
		}
		if !ok {
			return invalid("目标须为本空间中已存在的目录")
		}
		if err := work.store.Issue(ctx, id, req.SpaceId, req.Label, strings.Join(req.Scopes, ","), digest(token)); err != nil {
			return err
		}
		if err := ops.TokenID(id).GrantCase(ctx, work.store.Q(ctx), req.FolderId); err != nil {
			return err
		}
		return work.store.Log(ctx, req.SpaceId, User(ctx).Email, "agent.grant", req.FolderId+"/"+id)
	})
	if err != nil {
		return "", "", err
	}
	return id, token, nil
}

// A restriction alone never authorizes an operation.
func validCaseScopes(scopes []string) bool {
	verb := false
	for _, scope := range scopes {
		if scope == wikirules.CaseReviewScope {
			continue
		}
		if wikirules.ScopeKind(scope) != "case_verb" {
			return false
		}
		verb = true
	}
	return verb
}

func (work *Workspace) caseAccess(ctx context.Context, space, folder, action string) (caseAccess, error) {
	var a caseAccess
	key, _ := ctx.Value(caseKey{}).(string)
	if key == "" || !wikirules.ValidCaseAction(action) {
		return a, Denied()
	}
	caseAccessRow, err := work.store.Q(ctx).CaseAccess(ctx, queries.CaseAccessParams{
		Digest:   key,
		SpaceID:  space,
		FolderID: folder,
		Scope:    textParam("case:" + action),
	})
	if err != nil {
		return a, Denied()
	}
	a.id, a.label, a.review = caseAccessRow.ID, caseAccessRow.Label, caseAccessRow.CanReview
	return a, nil
}

func (work *Workspace) authorizeCase(ctx context.Context, header string, request protoreflect.Message) (context.Context, error) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return nil, Denied()
	}
	space := field(request, "space_id")
	ctx = context.WithValue(ctx, caseKey{}, digest(token))
	ctx = context.WithValue(ctx, caseReceiptKey{}, &caseReceipt{})
	a, err := work.caseAccess(ctx, space, field(request, "folder_id"), field(request, "action"))
	if err != nil {
		return nil, err
	}
	agent := grant{id: a.principalID(), space: space, permissions: []string{"case:write"}}
	return context.WithValue(ctx, grantKey{}, agent), nil
}

// A token's plaintext is delivered once. The issuer must still hold the
// original administrative grant and the selected folder must still exist.
func (work *Workspace) CheckTokenDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if g.space != field(request, "space_id") {
			return Denied()
		}
		if err := work.requireMemberPermission(ctx, g.space, "space:token"); err != nil {
			return err
		}
		if folder := field(request, "folder_id"); folder != "" {
			if valid, err := ops.SpaceID(g.space).ValidFolder(ctx, work.store.Q(ctx), folder); err != nil || !valid {
				return Denied()
			}
		}
		return nil
	})
}

type caseReceiptKey struct{}
type caseReceipt struct {
	id, version, sum                   string
	conflict, declined                 bool
	review                             string
	origin, key, event, folder, action string
}

func (r *caseReceipt) matches(m protoreflect.Message) bool {
	return (r.id != "" || r.review != "") && r.origin == field(m, "system") && r.key == field(m, "case_id") &&
		r.event == field(m, "event_id") && r.folder == field(m, "folder_id") && r.action == field(m, "action")
}

func (r *caseReceipt) verifyEvent(current, sum, version string, err error) error {
	if r.conflict {
		// A conflicting write has no event yet. It reports the current
		// head so it too becomes stale if another writer commits first.
		if !errors.Is(err, sql.ErrNoRows) || current == "" || current != r.version {
			return Denied()
		}
		return nil
	}
	if err != nil || r.sum != sum || r.version != version {
		return Denied()
	}
	return nil
}

// Check the recorded event even for a replay. An item may have left the
// granted folder while the writer was notifying active peers.
func (work *Workspace) CheckCaseDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	receipt, ok := ctx.Value(caseReceiptKey{}).(*caseReceipt)
	if !ok || g.space != field(request, "space_id") || !receipt.matches(request) {
		return Denied()
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		a, err := work.caseAccess(ctx, g.space, receipt.folder, receipt.action)
		if err != nil || a.principalID() != g.id {
			return Denied()
		}
		id, current, err := work.caseTarget(ctx, g.space, receipt.origin, receipt.key, receipt.folder, receipt.action)
		if err != nil {
			return Denied()
		}
		if receipt.review != "" {
			return work.verifyCaseProposal(ctx, g.space, a, receipt)
		}
		if id != receipt.id {
			return Denied()
		}
		event, err := work.store.Q(ctx).CaseEvent(ctx, queries.CaseEventParams{
			SpaceID: g.space,
			Origin:  receipt.origin,
			CaseID:  receipt.key,
			EventID: receipt.event,
		})
		return receipt.verifyEvent(current, event.PayloadDigest, event.Cursor, err)
	})
}
