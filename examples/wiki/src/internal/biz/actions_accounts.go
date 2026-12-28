package biz

import (
	"context"

	space "example.com/wiki/internal/biz/contracts/space"
)

func accountReply(user Account) *space.Account {
	return &space.Account{Name: user.Name, Email: user.Email, Permissions: accountPermissions()}
}
func (work *Workspace) RegisterAccount(ctx context.Context, request *space.RegisterAccountRequest) (*space.RegisterAccountResponse, error) {
	user, token, err := work.Signup(ctx, request.Email, request.Name, request.Passphrase)
	if err != nil {
		return nil, err
	}
	setSession(ctx, token)
	return &space.RegisterAccountResponse{Account: accountReply(user)}, nil
}
func (work *Workspace) LoginAccount(ctx context.Context, request *space.LoginAccountRequest) (*space.LoginAccountResponse, error) {
	user, token, err := work.Login(ctx, request.Email, request.Passphrase)
	if err != nil {
		return nil, err
	}
	setSession(ctx, token)
	return &space.LoginAccountResponse{Account: accountReply(user)}, nil
}
func (work *Workspace) CurrentAccount(ctx context.Context, _ *space.CurrentAccountRequest) (*space.CurrentAccountResponse, error) {
	return &space.CurrentAccountResponse{Account: accountReply(User(ctx))}, nil
}
func (work *Workspace) LogoutAccount(ctx context.Context, _ *space.LogoutAccountRequest) (*space.LogoutAccountResponse, error) {
	err := work.Logout(ctx, SessionToken(ctx))
	setSession(ctx, "")
	return &space.LogoutAccountResponse{}, err
}
func (work *Workspace) ChangePassword(ctx context.Context, request *space.ChangePasswordRequest) (*space.ChangePasswordResponse, error) {
	err := work.Change(ctx, request.Passphrase, request.Replacement)
	if err == nil {
		setSession(ctx, "")
	}
	return &space.ChangePasswordResponse{}, err
}
func (work *Workspace) ListMembers(ctx context.Context, request *space.ListMembersRequest) (*space.ListMembersResponse, error) {
	role, err := work.Role(ctx, request.SpaceId)
	if err != nil {
		return nil, err
	}
	members, err := work.Roster(ctx, request.SpaceId)
	reply := &space.ListMembersResponse{Role: role, Permissions: memberPermissions(role)}
	for _, member := range members {
		if member.Invitation != "" && role != "owner" && role != "admin" {
			continue
		}
		reply.Members = append(reply.Members, &space.Member{Email: member.Email, Role: member.Role, Name: member.Name, InvitationId: member.Invitation})
	}
	return reply, err
}
func (work *Workspace) ManageMember(ctx context.Context, request *space.ManageMemberRequest) (*space.ManageMemberResponse, error) {
	if request.Action == "create" {
		return nil, Denied()
	}
	return &space.ManageMemberResponse{}, work.Manage(ctx, request.SpaceId, request.Action, Member{Email: request.Email, Role: request.Role, Invitation: request.InvitationId})
}
func (work *Workspace) ForgotPassword(ctx context.Context, request *space.ForgotPasswordRequest) (*space.ForgotPasswordResponse, error) {
	return &space.ForgotPasswordResponse{}, work.SendReset(ctx, request.Email)
}
func (work *Workspace) ResetPassword(ctx context.Context, request *space.ResetPasswordRequest) (*space.ResetPasswordResponse, error) {
	return &space.ResetPasswordResponse{}, work.ResetSecret(ctx, request.Token, request.Replacement)
}
