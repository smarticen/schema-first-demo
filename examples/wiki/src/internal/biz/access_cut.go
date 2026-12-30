package biz

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	ops "example.com/wiki/gen/operations"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	kerrors "github.com/go-kratos/kratos/v3/errors"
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
	var c readCut
	cutEpochsRow, err := work.store.Q(ctx).CutEpochs(ctx, space)
	if err == nil {
		c.Generation = cutEpochsRow.Generation
		c.Inputs = cutEpochsRow.InputGeneration
		c.Permission = cutEpochsRow.PermissionEpoch
		c.Published = cutEpochsRow.PublishedInput
	}
	return c, err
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
		return nil
	} // Case operations verify their folder grant in the write transaction.
	role, err := ops.SpaceID(space).SessionGrant(ctx, work.store.Q(ctx), g.session)
	if err != nil || role != g.role {
		return Denied()
	}
	c, err := work.cut(ctx, space)
	if err != nil || c.Permission != g.at.Permission {
		return Denied()
	}
	return nil
}

func (work *Workspace) recheckAgent(ctx context.Context, token string, g grant) error {
	if len(g.permissions) == 0 {
		return Denied()
	}
	for _, scope := range g.permissions {
		if valid, err := ops.SpaceID(g.space).Digest(token).VerifyAgent(ctx, work.store.Q(ctx), textParam(scope)); err != nil || !valid {
			return Denied()
		}
	}
	return nil
}

func (work *Workspace) CheckAccountDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	if g, ok := ctx.Value(grantKey{}).(grant); ok && g.space == "" {
		return work.activeAccount(ctx)
	}
	return nil
}

func (work *Workspace) CheckContentDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	if g, _ := ctx.Value(grantKey{}).(grant); g.space != "" {
		return work.checkResult(ctx, g, true)
	}
	return nil
}

func (work *Workspace) CheckPermissionDelivery(ctx context.Context, _, _ protoreflect.Message) error {
	if g, _ := ctx.Value(grantKey{}).(grant); g.space != "" {
		return work.checkResult(ctx, g, false)
	}
	return nil
}

func (work *Workspace) checkResult(ctx context.Context, g grant, content bool) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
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
	tag := hmac.New(sha256.New, []byte(key))
	tag.Write(definitionJSON([]any{query, c}))
	return hex.EncodeToString(tag.Sum(nil)), nil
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
	tag := hmac.New(sha256.New, []byte(binding))
	tag.Write([]byte(id))
	return hex.EncodeToString(tag.Sum(nil))
}
