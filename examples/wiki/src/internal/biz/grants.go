package biz

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"strings"

	gen "example.com/wiki/internal/biz"
	retrieval "example.com/wiki/internal/biz/contracts/retrieval"
	space "example.com/wiki/internal/biz/contracts/space"
)

func (work *Workspace) ListAgentTokens(ctx context.Context, req *space.ListAgentTokensRequest) (*space.ListAgentTokensResponse, error) {
	result := &space.ListAgentTokensResponse{}
	err := each(ctx, work.store, gen.QueryAgentTokens, func(row *sql.Rows) error {
		token := &space.AgentToken{}
		var scopes string
		if err := row.Scan(&token.Id, &token.Label, &scopes, &token.Expires, &token.FolderId); err != nil {
			return err
		}
		token.Scopes = strings.Split(scopes, ",")
		result.Tokens = append(result.Tokens, token)
		return nil
	}, req.SpaceId)
	return result, err
}
func (work *Workspace) RevokeAgentToken(ctx context.Context, req *space.RevokeAgentTokenRequest) (*space.RevokeAgentTokenResponse, error) {
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkRequestPermission(ctx, req.SpaceId, "space:token"); err != nil {
			return err
		}
		if err := work.store.Write(ctx, gen.QueryRevokeAgent, req.SpaceId, req.TokenId); err != nil {
			return err
		}
		return work.store.Log(ctx, req.SpaceId, User(ctx).Email, "agent.revoke", req.TokenId)
	})
	return &space.RevokeAgentTokenResponse{}, err
}

func (work *Workspace) ShareMedia(ctx context.Context, req *retrieval.ShareMediaRequest) (*retrieval.ShareMediaResponse, error) {
	result := &retrieval.ShareMediaResponse{}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		s, err := work.asset(ctx, req.SpaceId, req.AssetId, req.Version)
		if err != nil {
			return err
		}
		if s.Asset == "" {
			return gen.ErrSourceNotFound
		}
		if err = work.store.Write(ctx, gen.QueryRevokeMedia, req.SpaceId, mediaSource(s.ID), s.Cursor, s.ID); err != nil {
			return err
		}
		action := "media.private"
		if req.Enabled {
			action = "media.share"
			token := rand.Text()
			if err = work.store.Write(ctx, gen.QueryShareMedia, req.SpaceId, mediaSource(s.ID), s.Cursor, digest(token), s.ID); err != nil {
				return err
			}
			result.Url = SignedLink(req.SpaceId, s, "asset") + "&share=" + url.QueryEscape(token)
		}
		return work.store.Log(ctx, req.SpaceId, User(ctx).Email, action, s.ID+"@"+s.Cursor)
	})
	return result, err
}

func (work *Workspace) verifyGrant(ctx context.Context, values url.Values) error {
	if (values.Get("kind") != "asset" && values.Get("kind") != "poster") || len(values["share"]) != 1 {
		return Denied()
	}
	var ok int
	err := work.store.One(ctx, gen.QueryVerifyMedia, values.Get("space"), mediaSource(values.Get("id")), values.Get("version"), digest(values.Get("share")), values.Get("id")).Scan(&ok)
	if err != nil || ok != 1 {
		return Denied()
	}
	return nil
}
