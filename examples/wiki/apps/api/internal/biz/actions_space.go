package biz

import (
	"context"

	spacev1 "example.com/wiki/internal/domain/contracts/space"
	ops "example.com/wiki/internal/operations"
)

func (work *Workspace) InviteMember(ctx context.Context, req *spacev1.InviteMemberRequest) (*spacev1.InviteMemberResponse, error) {
	id, token, err := work.Invite(ctx, req.SpaceId, req.Email, req.Role)
	if err != nil {
		return nil, err
	}
	if err = Deliver(req.Email, "invite", token); err != nil {
		_ = work.Manage(ctx, req.SpaceId, "cancel", Member{Invitation: id})
		return nil, err
	}
	return &spacev1.InviteMemberResponse{InvitationId: id}, nil
}
func (work *Workspace) AcceptInvitation(ctx context.Context, req *spacev1.AcceptInvitationRequest) (*spacev1.AcceptInvitationResponse, error) {
	key := digest(req.Token)
	if req.InvitationId != "" {
		if req.Token != "" {
			return nil, invalid("请选择一种入邀方式")
		}
		invitationDigestRow, err := ops.Email(User(ctx).Email).InvitationDigest(ctx, work.store.Q(ctx), req.InvitationId)
		if err != nil {
			return nil, invalid("邀请已使用或失效")
		}
		key = invitationDigestRow
	}
	space, role, err := work.acceptDigest(ctx, key)
	return &spacev1.AcceptInvitationResponse{SpaceId: space, Role: role}, err
}
func (work *Workspace) IssueAgentToken(ctx context.Context, req *spacev1.IssueAgentTokenRequest) (*spacev1.IssueAgentTokenResponse, error) {
	id, token, err := work.issueGrant(ctx, req)
	return &spacev1.IssueAgentTokenResponse{TokenId: id, TokenPreview: token[:min(10, len(token))], Token: token}, err
}
