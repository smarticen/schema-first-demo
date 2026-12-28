package biz

import (
	"context"

	spacev1 "example.com/wiki/internal/biz/contracts/space"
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
	space, role, err := work.Accept(ctx, req.Token)
	return &spacev1.AcceptInvitationResponse{SpaceId: space, Role: role}, err
}
func (work *Workspace) IssueAgentToken(ctx context.Context, req *spacev1.IssueAgentTokenRequest) (*spacev1.IssueAgentTokenResponse, error) {
	id, token, err := work.Issue(ctx, req.SpaceId, req.Label, req.Scopes)
	return &spacev1.IssueAgentTokenResponse{TokenId: id, TokenPreview: token[:min(10, len(token))], Token: token}, err
}
