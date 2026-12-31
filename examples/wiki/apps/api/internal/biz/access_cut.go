package biz

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/samber/lo"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// All four values belong to one database snapshot. Read them again at the
// boundary after work that may have yielded to a connector or model.
type readCut struct {
	Generation int64
	Inputs     int64
	Permission int64
	Published  int64
}

func (work *Workspace) cut(ctx context.Context, space string) (readCut, error) {
	row, err := work.store.Q(ctx).CutEpochs(ctx, space)
	return discardOnError(readCut{Generation: row.Generation, Inputs: row.InputGeneration,
		Permission: row.PermissionEpoch, Published: row.PublishedInput}, err)
}

func (work *Workspace) recheck(ctx context.Context, space string) error {
	g, ok := ctx.Value(grantKey{}).(grant)
	// Trusted in-process workers and registration have no request grant.
	if !ok || g.space == "" {
		return nil
	}
	if g.space != space {
		return Denied()
	}
	if g.room != "" {
		return work.recheckRoom(ctx, g)
	}
	if token, ok := strings.CutPrefix(g.id, "agent/"); ok {
		return work.recheckAgent(ctx, token, g)
	}
	if g.session == "" {
		return nil // Case operations check the folder grant in their write transaction.
	}
	role, err := ops.SpaceID(g.space).SessionGrant(ctx, work.store.Q(ctx), g.session)
	if err != nil || role != g.role {
		return Denied()
	}
	c, err := work.cut(ctx, space)
	return requireAccess(err == nil && c.Permission == g.at.Permission)
}

func (work *Workspace) recheckAgent(ctx context.Context, token string, g grant) error {
	agent := ops.SpaceID(g.space).Digest(token)
	return requireAccess(len(g.permissions) > 0 && lo.EveryBy(g.permissions, func(scope string) bool {
		valid, err := agent.VerifyAgent(ctx, work.store.Q(ctx), textParam(scope))
		return err == nil && valid
	}))
}

func (work *Workspace) CheckAccountDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	if g, ok := ctx.Value(grantKey{}).(grant); ok && g.space == "" {
		return work.activeAccount(ctx)
	}
	return nil
}

func (work *Workspace) CheckContentDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	return work.checkResult(ctx, true)
}

func (work *Workspace) CheckPermissionDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	return work.checkResult(ctx, false)
}

func (work *Workspace) withDeliveryGrant(ctx context.Context, check func(context.Context, grant) error) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		return check(ctx, g)
	})
}

func (work *Workspace) checkResult(ctx context.Context, content bool) error {
	return work.withDeliveryGrant(ctx, func(ctx context.Context, g grant) error {
		if err := work.recheck(ctx, g.space); err != nil {
			return err
		}
		now, err := work.cut(ctx, g.space)
		if err != nil || now.Permission != g.at.Permission {
			return Denied()
		}
		if content && now != g.at {
			return kerrors.BadRequest("WORKSPACE_SNAPSHOT_CHANGED", "资料或发布已变化，请重新查询")
		}
		return nil
	})
}

// A page boundary is meaningful only for this exact principal, request
// and publication. Never accept a bare page id from an earlier traversal.
func (work *Workspace) directoryBinding(ctx context.Context, req *wiki.BrowseDirectoryRequest) (string, error) {
	c, err := work.cut(ctx, req.SpaceId)
	if err != nil {
		return "", err
	}
	// Only the original data, publication, caller and query determine
	// directory order. Background embedding writes do not change it.
	g, _ := ctx.Value(grantKey{}).(grant)
	query := *req
	query.Cursor = ""
	key := digest(g.id + "\n" + g.session + "\n" + User(ctx).Email)
	return cursorTag(key, definitionJSON([]any{query, c})), nil
}

func cursorPage(cursor, binding string) (string, error) {
	if cursor == "" {
		return "", nil
	}
	id, tag, ok := strings.Cut(cursor, ".")
	if !ok || id == "" || !hmac.Equal([]byte(tag), []byte(pageCursorTag(id, binding))) {
		return "", invalid("目录或访问权限已更新，请从第一页开始")
	}
	return id, nil
}
func pageCursorTag(id, binding string) string {
	return cursorTag(binding, []byte(id))
}

func cursorTag(key string, payload []byte) string {
	tag := hmac.New(sha256.New, []byte(key))
	tag.Write(payload)
	return hex.EncodeToString(tag.Sum(nil))
}
