package biz

import (
	"context"
	"crypto/rand"
	"net/url"
	"strings"

	"example.com/wiki/internal/domain"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	space "example.com/wiki/internal/domain/contracts/space"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

func (work *Workspace) ListAgentTokens(ctx context.Context, req *space.ListAgentTokensRequest) (*space.ListAgentTokensResponse, error) {
	rows := readRows(work.store.Q(ctx).AgentTokens(ctx, req.SpaceId))
	tokens, err := collect(rows, func(row queries.AgentTokensRow) (*space.AgentToken, error) {
		token, err := ops.ProjectAgentTokens(row)
		if err == nil {
			token.Scopes = strings.Split(row.Scopes, ",")
		}
		return token, err
	})
	return &space.ListAgentTokensResponse{Tokens: tokens}, err
}
func (work *Workspace) ApplyRevokeAgentToken(ctx context.Context, req *space.RevokeAgentTokenRequest, _ *space.RevokeAgentTokenResponse) error {
	if err := work.checkRequestPermission(ctx, req.SpaceId, "space:token"); err != nil {
		return err
	}
	if err := ops.SpaceID(req.SpaceId).RevokeAgent(ctx, work.store.Q(ctx), req.TokenId); err != nil {
		return err
	}
	return work.store.Log(ctx, req.SpaceId, User(ctx).Email, "agent.revoke", req.TokenId)
}

func (work *Workspace) ApplyShareMedia(ctx context.Context, req *retrieval.ShareMediaRequest, result *retrieval.ShareMediaResponse) error {
	s, err := work.asset(ctx, req.SpaceId, req.AssetId, req.Version)
	if err != nil {
		return err
	}
	if s.Asset == "" {
		return domain.ErrSourceNotFound
	}
	if err = ops.SpaceID(req.SpaceId).SourceID(mediaSource(s.ID)).
		AssetID(s.ID).Cursor(s.Cursor).RevokeMedia(ctx, work.store.Q(ctx)); err != nil {
		return err
	}
	action := "media.private"
	if req.Enabled {
		action = "media.share"
		token := rand.Text()
		if err = ops.SpaceID(req.SpaceId).Digest(digest(token)).AssetID(s.ID).Cursor(s.Cursor).
			SourceID(mediaSource(s.ID)).ShareMedia(ctx, work.store.Q(ctx)); err != nil {
			return err
		}
		result.Url = SignedLink(req.SpaceId, s, "asset") + "&share=" + url.QueryEscape(token)
	}
	return work.store.Log(ctx, req.SpaceId, User(ctx).Email, action, s.ID+"@"+s.Cursor)
}

func (work *Workspace) verifyGrant(ctx context.Context, values url.Values) error {
	if (values.Get("kind") != "asset" && values.Get("kind") != "poster") || len(values["share"]) != 1 {
		return Denied()
	}
	ok, err := ops.SpaceID(values.Get("space")).Digest(digest(values.Get("share"))).
		AssetID(values.Get("id")).Cursor(values.Get("version")).
		SourceID(mediaSource(values.Get("id"))).VerifyMedia(ctx, work.store.Q(ctx))
	return requireAccess(err == nil && ok == 1)
}
