package biz

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
	"github.com/samber/lo"
	"google.golang.org/protobuf/reflect/protoreflect"

	space "example.com/wiki/internal/domain/contracts/space"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/wikirules"
)

type caseAccess queries.CaseAccessRow

func (a caseAccess) principalID() string { return "case/" + a.ID }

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
	return work.issueToken(ctx, req.SpaceId, req.Label, req.Scopes, req.FolderId)
}

// Only a folder grant needs the additional scope binding and audit entry.
// They must commit with the token, after the same permission recheck.
func (work *Workspace) issueToken(ctx context.Context, space, label string, scopes []string, folder string) (string, string, error) {
	id, token := uuid.NewString(), "wiki_"+rand.Text()
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkRequestPermission(ctx, space, "space:token"); err != nil {
			return err
		}
		if folder != "" {
			ok, err := ops.SpaceID(space).ValidFolder(ctx, work.store.Q(ctx), folder)
			if err != nil {
				return err
			}
			if !ok {
				return invalid("目标须为本空间中已存在的目录")
			}
		}
		if err := work.store.Issue(ctx, id, space, label, strings.Join(scopes, ","), digest(token)); err != nil || folder == "" {
			return err
		}
		if err := ops.TokenID(id).GrantCase(ctx, work.store.Q(ctx), folder); err != nil {
			return err
		}
		return work.store.Log(ctx, space, User(ctx).Email, "agent.grant", folder+"/"+id)
	})
	if err != nil {
		return "", "", err
	}
	return id, token, nil
}

// A restriction alone never authorizes an operation.
func validCaseScopes(scopes []string) bool {
	verbs := lo.Without(scopes, wikirules.CaseReviewScope)
	return len(verbs) > 0 && lo.EveryBy(verbs, func(scope string) bool { return wikirules.ScopeKind(scope) == "case_verb" })
}

func (work *Workspace) caseAccess(ctx context.Context, key, space, folder, action string) (caseAccess, error) {
	if key == "" || !wikirules.ValidCaseAction(action) {
		return caseAccess{}, Denied()
	}
	row, err := ops.SpaceID(space).Digest(key).
		FolderID(folder).Scope(textParam("case:"+action)).CaseAccess(ctx, work.store.Q(ctx))
	return discardOnError(caseAccess(row), requireAccess(err == nil))
}

func (work *Workspace) authorizeCase(ctx context.Context, header string, request protoreflect.Message) (context.Context, error) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return nil, Denied()
	}
	space := field(request, "space_id")
	key := digest(token)
	a, err := work.caseAccess(ctx, key, space, field(request, "folder_id"), field(request, "action"))
	if err != nil {
		return nil, err
	}
	agent := grant{id: a.principalID(), space: space, permissions: []string{"case:write"}, caseTokenDigest: key, receipt: &caseReceipt{}}
	return context.WithValue(ctx, grantKey{}, agent), nil
}

// A token's plaintext is delivered once. The issuer must still hold the
// original administrative grant and the selected folder must still exist.
func (work *Workspace) CheckTokenDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	return work.withDeliveryGrant(ctx, func(ctx context.Context, g grant) error {
		if g.space != field(request, "space_id") {
			return Denied()
		}
		if err := work.requireMemberPermission(ctx, g.space, "space:token"); err != nil {
			return err
		}
		if folder := field(request, "folder_id"); folder != "" {
			valid, err := ops.SpaceID(g.space).ValidFolder(ctx, work.store.Q(ctx), folder)
			return requireAccess(err == nil && valid)
		}
		return nil
	})
}

type caseReceipt struct {
	wiki.WriteCaseResponse
	sum, origin, key, event, folder, action string
}

func (r *caseReceipt) matches(m protoreflect.Message) bool {
	return (r.Id != "" || r.ReviewId != "") && r.origin == field(m, "system") && r.key == field(m, "case_id") &&
		r.event == field(m, "event_id") && r.folder == field(m, "folder_id") && r.action == field(m, "action")
}

func (r *caseReceipt) verifyEvent(current string, event queries.CaseEventRow, err error) error {
	if r.Conflict {
		// A conflicting write has no event yet. Its reported head can go stale.
		return requireAccess(errors.Is(err, sql.ErrNoRows) && current != "" && current == r.Version)
	}
	return requireAccess(err == nil && r.sum == event.PayloadDigest && r.Version == event.Cursor)
}

// Check the recorded event even for a replay. An item may have left the
// granted folder while the writer was notifying active peers.
func (work *Workspace) CheckCaseDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	receipt := g.receipt
	if receipt == nil || g.space != field(request, "space_id") || !receipt.matches(request) {
		return Denied()
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		a, err := work.caseAccess(ctx, g.caseTokenDigest, g.space, receipt.folder, receipt.action)
		if err != nil || a.principalID() != g.id {
			return Denied()
		}
		id, current, err := work.caseTarget(ctx, g.space, receipt.origin, receipt.key, receipt.folder, receipt.action)
		if err != nil {
			return Denied()
		}
		if receipt.ReviewId != "" {
			return work.verifyCaseProposal(ctx, g.space, a, receipt)
		}
		if id != receipt.Id {
			return Denied()
		}
		event, err := ops.SpaceID(g.space).Origin(receipt.origin).
			CaseID(receipt.key).EventID(receipt.event).CaseEvent(ctx, work.store.Q(ctx))
		return receipt.verifyEvent(current, event, err)
	})
}
