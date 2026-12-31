package biz

import (
	"context"

	"example.com/wiki/api/space/v1/rbac"
	space "example.com/wiki/internal/domain/contracts/space"
	ops "example.com/wiki/internal/operations"
)

func accountReply(user Account) *space.Account {
	return &space.Account{Name: user.Name, Email: user.Email, Role: accountRole}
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
	// Exclude private invitation rows before projecting the public fields.
	invites := rbac.HasPermission(role, "space:write")
	rows := readRows(ops.SpaceID(request.SpaceId).ListSpaceRoster(ctx, work.store.Q(ctx), invites))
	members, err := scanList(rows, ops.ProjectListSpaceRoster, false)
	return &space.ListMembersResponse{Role: role, Members: members}, err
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
