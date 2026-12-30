package biz

import (
	"context"
	"crypto/rand"
	"net/url"
	"strings"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	retrieval "example.com/wiki/internal/biz/contracts/retrieval"
	space "example.com/wiki/internal/biz/contracts/space"
	queries "example.com/wiki/internal/queries"
)

func (work *Workspace) ListAgentTokens(ctx context.Context, req *space.ListAgentTokensRequest) (*space.ListAgentTokensResponse, error) {
	result := &space.ListAgentTokensResponse{}
	err := readRows(work.store.Q(ctx).AgentTokens(ctx, req.SpaceId)).each(func(record queries.AgentTokensRow) error {
		token := &space.AgentToken{}
		var scopes string
		token.Id = record.ID
		token.Label = record.Label
		scopes = record.Scopes
		token.Expires = record.Expires
		token.FolderId = record.FolderID
		token.Scopes = strings.Split(scopes, ",")
		result.Tokens = append(result.Tokens, token)
		return nil
	})
	return result, err
}
func (work *Workspace) RevokeAgentToken(ctx context.Context, req *space.RevokeAgentTokenRequest) (*space.RevokeAgentTokenResponse, error) {
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.checkRequestPermission(ctx, req.SpaceId, "space:token"); err != nil {
			return err
		}
		if err := ops.SpaceID(req.SpaceId).RevokeAgent(ctx, work.store.Q(ctx), req.TokenId); err != nil {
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
		if err = work.store.Q(ctx).RevokeMedia(ctx, queries.RevokeMediaParams{
			SpaceID:  req.SpaceId,
			SourceID: mediaSource(s.ID),
			Cursor:   s.Cursor,
			AssetID:  s.ID,
		}); err != nil {
			return err
		}
		action := "media.private"
		if req.Enabled {
			action = "media.share"
			token := rand.Text()
			if err = work.store.Q(ctx).ShareMedia(ctx, queries.ShareMediaParams{
				SpaceID:  req.SpaceId,
				SourceID: mediaSource(s.ID),
				Cursor:   s.Cursor,
				Digest:   digest(token),
				AssetID:  s.ID,
			}); err != nil {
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
	ok, err := work.store.Q(ctx).VerifyMedia(ctx, queries.VerifyMediaParams{
		SpaceID:  values.Get("space"),
		SourceID: mediaSource(values.Get("id")),
		Cursor:   values.Get("version"),
		Digest:   digest(values.Get("share")),
		AssetID:  values.Get("id"),
	})
	if err != nil || ok != 1 {
		return Denied()
	}
	return nil
}
