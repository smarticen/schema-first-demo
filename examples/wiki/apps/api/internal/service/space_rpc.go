package service

import (
	context "context"
	v1 "example.com/wiki/api/space/v1"
	space "example.com/wiki/internal/domain/contracts/space"
)

func decodeSpaceService_AcceptInvitationRequest(src *v1.AcceptInvitationRequest) (*space.AcceptInvitationRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.AcceptInvitationRequest)
	{
		v := src.Token
		dst.Token = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func encodeSpaceService_AcceptInvitationRequest(src *space.AcceptInvitationRequest) (*v1.AcceptInvitationRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.AcceptInvitationRequest)
	{
		v := src.Token
		dst.Token = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func decodeSpaceService_AcceptInvitationResponse(src *v1.AcceptInvitationResponse) (*space.AcceptInvitationResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.AcceptInvitationResponse)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func encodeSpaceService_AcceptInvitationResponse(src *space.AcceptInvitationResponse) (*v1.AcceptInvitationResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.AcceptInvitationResponse)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func decodeSpaceService_Account(src *v1.Account) (*space.Account, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.Account)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func encodeSpaceService_Account(src *space.Account) (*v1.Account, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.Account)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func decodeSpaceService_AgentToken(src *v1.AgentToken) (*space.AgentToken, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.AgentToken)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]string, len(src.Scopes))
			for k, value := range src.Scopes {
				v := value
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.Expires
		dst.Expires = v
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	return dst, nil
}
func encodeSpaceService_AgentToken(src *space.AgentToken) (*v1.AgentToken, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.AgentToken)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]string, len(src.Scopes))
			for k, value := range src.Scopes {
				v := value
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.Expires
		dst.Expires = v
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	return dst, nil
}
func decodeSpaceService_ChangePasswordRequest(src *v1.ChangePasswordRequest) (*space.ChangePasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ChangePasswordRequest)
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	{
		v := src.Replacement
		dst.Replacement = v
	}
	return dst, nil
}
func encodeSpaceService_ChangePasswordRequest(src *space.ChangePasswordRequest) (*v1.ChangePasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ChangePasswordRequest)
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	{
		v := src.Replacement
		dst.Replacement = v
	}
	return dst, nil
}
func decodeSpaceService_ChangePasswordResponse(src *v1.ChangePasswordResponse) (*space.ChangePasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ChangePasswordResponse)
	return dst, nil
}
func encodeSpaceService_ChangePasswordResponse(src *space.ChangePasswordResponse) (*v1.ChangePasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ChangePasswordResponse)
	return dst, nil
}
func decodeSpaceService_CurrentAccountRequest(src *v1.CurrentAccountRequest) (*space.CurrentAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.CurrentAccountRequest)
	return dst, nil
}
func encodeSpaceService_CurrentAccountRequest(src *space.CurrentAccountRequest) (*v1.CurrentAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.CurrentAccountRequest)
	return dst, nil
}
func decodeSpaceService_CurrentAccountResponse(src *v1.CurrentAccountResponse) (*space.CurrentAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.CurrentAccountResponse)
	{
		v, err := decodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func encodeSpaceService_CurrentAccountResponse(src *space.CurrentAccountResponse) (*v1.CurrentAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.CurrentAccountResponse)
	{
		v, err := encodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func decodeSpaceService_DevLetter(src *v1.DevLetter) (*space.DevLetter, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.DevLetter)
	{
		v := src.To
		dst.To = v
	}
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		v := src.Link
		dst.Link = v
	}
	return dst, nil
}
func encodeSpaceService_DevLetter(src *space.DevLetter) (*v1.DevLetter, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.DevLetter)
	{
		v := src.To
		dst.To = v
	}
	{
		v := src.Subject
		dst.Subject = v
	}
	{
		v := src.Link
		dst.Link = v
	}
	return dst, nil
}
func decodeSpaceService_ForgotPasswordRequest(src *v1.ForgotPasswordRequest) (*space.ForgotPasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ForgotPasswordRequest)
	{
		v := src.Email
		dst.Email = v
	}
	return dst, nil
}
func encodeSpaceService_ForgotPasswordRequest(src *space.ForgotPasswordRequest) (*v1.ForgotPasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ForgotPasswordRequest)
	{
		v := src.Email
		dst.Email = v
	}
	return dst, nil
}
func decodeSpaceService_ForgotPasswordResponse(src *v1.ForgotPasswordResponse) (*space.ForgotPasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ForgotPasswordResponse)
	return dst, nil
}
func encodeSpaceService_ForgotPasswordResponse(src *space.ForgotPasswordResponse) (*v1.ForgotPasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ForgotPasswordResponse)
	return dst, nil
}
func decodeSpaceService_InviteMemberRequest(src *v1.InviteMemberRequest) (*space.InviteMemberRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.InviteMemberRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func encodeSpaceService_InviteMemberRequest(src *space.InviteMemberRequest) (*v1.InviteMemberRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.InviteMemberRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func decodeSpaceService_InviteMemberResponse(src *v1.InviteMemberResponse) (*space.InviteMemberResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.InviteMemberResponse)
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	{
		v := src.Token
		dst.Token = v
	}
	return dst, nil
}
func encodeSpaceService_InviteMemberResponse(src *space.InviteMemberResponse) (*v1.InviteMemberResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.InviteMemberResponse)
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	{
		v := src.Token
		dst.Token = v
	}
	return dst, nil
}
func decodeSpaceService_IssueAgentTokenRequest(src *v1.IssueAgentTokenRequest) (*space.IssueAgentTokenRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.IssueAgentTokenRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]string, len(src.Scopes))
			for k, value := range src.Scopes {
				v := value
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	return dst, nil
}
func encodeSpaceService_IssueAgentTokenRequest(src *space.IssueAgentTokenRequest) (*v1.IssueAgentTokenRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.IssueAgentTokenRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Label
		dst.Label = v
	}
	{
		if src.Scopes != nil {
			dst.Scopes = make([]string, len(src.Scopes))
			for k, value := range src.Scopes {
				v := value
				dst.Scopes[k] = v
			}
		}
	}
	{
		v := src.FolderId
		dst.FolderId = v
	}
	return dst, nil
}
func decodeSpaceService_IssueAgentTokenResponse(src *v1.IssueAgentTokenResponse) (*space.IssueAgentTokenResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.IssueAgentTokenResponse)
	{
		v := src.TokenId
		dst.TokenId = v
	}
	{
		v := src.TokenPreview
		dst.TokenPreview = v
	}
	{
		v := src.Token
		dst.Token = v
	}
	return dst, nil
}
func encodeSpaceService_IssueAgentTokenResponse(src *space.IssueAgentTokenResponse) (*v1.IssueAgentTokenResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.IssueAgentTokenResponse)
	{
		v := src.TokenId
		dst.TokenId = v
	}
	{
		v := src.TokenPreview
		dst.TokenPreview = v
	}
	{
		v := src.Token
		dst.Token = v
	}
	return dst, nil
}
func decodeSpaceService_ListAgentTokensRequest(src *v1.ListAgentTokensRequest) (*space.ListAgentTokensRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListAgentTokensRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func encodeSpaceService_ListAgentTokensRequest(src *space.ListAgentTokensRequest) (*v1.ListAgentTokensRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListAgentTokensRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func decodeSpaceService_ListAgentTokensResponse(src *v1.ListAgentTokensResponse) (*space.ListAgentTokensResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListAgentTokensResponse)
	{
		if src.Tokens != nil {
			dst.Tokens = make([]*space.AgentToken, len(src.Tokens))
			for k, value := range src.Tokens {
				v, err := decodeSpaceService_AgentToken(value)
				if err != nil {
					return nil, err
				}
				dst.Tokens[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSpaceService_ListAgentTokensResponse(src *space.ListAgentTokensResponse) (*v1.ListAgentTokensResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListAgentTokensResponse)
	{
		if src.Tokens != nil {
			dst.Tokens = make([]*v1.AgentToken, len(src.Tokens))
			for k, value := range src.Tokens {
				v, err := encodeSpaceService_AgentToken(value)
				if err != nil {
					return nil, err
				}
				dst.Tokens[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSpaceService_ListDevLettersRequest(src *v1.ListDevLettersRequest) (*space.ListDevLettersRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListDevLettersRequest)
	return dst, nil
}
func encodeSpaceService_ListDevLettersRequest(src *space.ListDevLettersRequest) (*v1.ListDevLettersRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListDevLettersRequest)
	return dst, nil
}
func decodeSpaceService_ListDevLettersResponse(src *v1.ListDevLettersResponse) (*space.ListDevLettersResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListDevLettersResponse)
	{
		if src.Letters != nil {
			dst.Letters = make([]*space.DevLetter, len(src.Letters))
			for k, value := range src.Letters {
				v, err := decodeSpaceService_DevLetter(value)
				if err != nil {
					return nil, err
				}
				dst.Letters[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSpaceService_ListDevLettersResponse(src *space.ListDevLettersResponse) (*v1.ListDevLettersResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListDevLettersResponse)
	{
		if src.Letters != nil {
			dst.Letters = make([]*v1.DevLetter, len(src.Letters))
			for k, value := range src.Letters {
				v, err := encodeSpaceService_DevLetter(value)
				if err != nil {
					return nil, err
				}
				dst.Letters[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSpaceService_ListMembersRequest(src *v1.ListMembersRequest) (*space.ListMembersRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListMembersRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func encodeSpaceService_ListMembersRequest(src *space.ListMembersRequest) (*v1.ListMembersRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListMembersRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	return dst, nil
}
func decodeSpaceService_ListMembersResponse(src *v1.ListMembersResponse) (*space.ListMembersResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ListMembersResponse)
	{
		if src.Members != nil {
			dst.Members = make([]*space.Member, len(src.Members))
			for k, value := range src.Members {
				v, err := decodeSpaceService_Member(value)
				if err != nil {
					return nil, err
				}
				dst.Members[k] = v
			}
		}
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func encodeSpaceService_ListMembersResponse(src *space.ListMembersResponse) (*v1.ListMembersResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ListMembersResponse)
	{
		if src.Members != nil {
			dst.Members = make([]*v1.Member, len(src.Members))
			for k, value := range src.Members {
				v, err := encodeSpaceService_Member(value)
				if err != nil {
					return nil, err
				}
				dst.Members[k] = v
			}
		}
	}
	{
		v := src.Role
		dst.Role = v
	}
	return dst, nil
}
func decodeSpaceService_LoginAccountRequest(src *v1.LoginAccountRequest) (*space.LoginAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.LoginAccountRequest)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	return dst, nil
}
func encodeSpaceService_LoginAccountRequest(src *space.LoginAccountRequest) (*v1.LoginAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.LoginAccountRequest)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	return dst, nil
}
func decodeSpaceService_LoginAccountResponse(src *v1.LoginAccountResponse) (*space.LoginAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.LoginAccountResponse)
	{
		v, err := decodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func encodeSpaceService_LoginAccountResponse(src *space.LoginAccountResponse) (*v1.LoginAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.LoginAccountResponse)
	{
		v, err := encodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func decodeSpaceService_LogoutAccountRequest(src *v1.LogoutAccountRequest) (*space.LogoutAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.LogoutAccountRequest)
	return dst, nil
}
func encodeSpaceService_LogoutAccountRequest(src *space.LogoutAccountRequest) (*v1.LogoutAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.LogoutAccountRequest)
	return dst, nil
}
func decodeSpaceService_LogoutAccountResponse(src *v1.LogoutAccountResponse) (*space.LogoutAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.LogoutAccountResponse)
	return dst, nil
}
func encodeSpaceService_LogoutAccountResponse(src *space.LogoutAccountResponse) (*v1.LogoutAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.LogoutAccountResponse)
	return dst, nil
}
func decodeSpaceService_ManageMemberRequest(src *v1.ManageMemberRequest) (*space.ManageMemberRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ManageMemberRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Action
		dst.Action = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func encodeSpaceService_ManageMemberRequest(src *space.ManageMemberRequest) (*v1.ManageMemberRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ManageMemberRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Action
		dst.Action = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func decodeSpaceService_ManageMemberResponse(src *v1.ManageMemberResponse) (*space.ManageMemberResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ManageMemberResponse)
	return dst, nil
}
func encodeSpaceService_ManageMemberResponse(src *space.ManageMemberResponse) (*v1.ManageMemberResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ManageMemberResponse)
	return dst, nil
}
func decodeSpaceService_Member(src *v1.Member) (*space.Member, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.Member)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func encodeSpaceService_Member(src *space.Member) (*v1.Member, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.Member)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.InvitationId
		dst.InvitationId = v
	}
	return dst, nil
}
func decodeSpaceService_MySpacesRequest(src *v1.MySpacesRequest) (*space.MySpacesRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.MySpacesRequest)
	return dst, nil
}
func encodeSpaceService_MySpacesRequest(src *space.MySpacesRequest) (*v1.MySpacesRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.MySpacesRequest)
	return dst, nil
}
func decodeSpaceService_MySpacesResponse(src *v1.MySpacesResponse) (*space.MySpacesResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.MySpacesResponse)
	{
		if src.Spaces != nil {
			dst.Spaces = make([]*space.SpaceSummary, len(src.Spaces))
			for k, value := range src.Spaces {
				v, err := decodeSpaceService_SpaceSummary(value)
				if err != nil {
					return nil, err
				}
				dst.Spaces[k] = v
			}
		}
	}
	{
		if src.Invitations != nil {
			dst.Invitations = make([]*space.SpaceInvitation, len(src.Invitations))
			for k, value := range src.Invitations {
				v, err := decodeSpaceService_SpaceInvitation(value)
				if err != nil {
					return nil, err
				}
				dst.Invitations[k] = v
			}
		}
	}
	return dst, nil
}
func encodeSpaceService_MySpacesResponse(src *space.MySpacesResponse) (*v1.MySpacesResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.MySpacesResponse)
	{
		if src.Spaces != nil {
			dst.Spaces = make([]*v1.SpaceSummary, len(src.Spaces))
			for k, value := range src.Spaces {
				v, err := encodeSpaceService_SpaceSummary(value)
				if err != nil {
					return nil, err
				}
				dst.Spaces[k] = v
			}
		}
	}
	{
		if src.Invitations != nil {
			dst.Invitations = make([]*v1.SpaceInvitation, len(src.Invitations))
			for k, value := range src.Invitations {
				v, err := encodeSpaceService_SpaceInvitation(value)
				if err != nil {
					return nil, err
				}
				dst.Invitations[k] = v
			}
		}
	}
	return dst, nil
}
func decodeSpaceService_RegisterAccountRequest(src *v1.RegisterAccountRequest) (*space.RegisterAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.RegisterAccountRequest)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	return dst, nil
}
func encodeSpaceService_RegisterAccountRequest(src *space.RegisterAccountRequest) (*v1.RegisterAccountRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RegisterAccountRequest)
	{
		v := src.Email
		dst.Email = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Passphrase
		dst.Passphrase = v
	}
	return dst, nil
}
func decodeSpaceService_RegisterAccountResponse(src *v1.RegisterAccountResponse) (*space.RegisterAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.RegisterAccountResponse)
	{
		v, err := decodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func encodeSpaceService_RegisterAccountResponse(src *space.RegisterAccountResponse) (*v1.RegisterAccountResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RegisterAccountResponse)
	{
		v, err := encodeSpaceService_Account(src.Account)
		if err != nil {
			return nil, err
		}
		dst.Account = v
	}
	return dst, nil
}
func decodeSpaceService_ResetPasswordRequest(src *v1.ResetPasswordRequest) (*space.ResetPasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ResetPasswordRequest)
	{
		v := src.Token
		dst.Token = v
	}
	{
		v := src.Replacement
		dst.Replacement = v
	}
	return dst, nil
}
func encodeSpaceService_ResetPasswordRequest(src *space.ResetPasswordRequest) (*v1.ResetPasswordRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ResetPasswordRequest)
	{
		v := src.Token
		dst.Token = v
	}
	{
		v := src.Replacement
		dst.Replacement = v
	}
	return dst, nil
}
func decodeSpaceService_ResetPasswordResponse(src *v1.ResetPasswordResponse) (*space.ResetPasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.ResetPasswordResponse)
	return dst, nil
}
func encodeSpaceService_ResetPasswordResponse(src *space.ResetPasswordResponse) (*v1.ResetPasswordResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.ResetPasswordResponse)
	return dst, nil
}
func decodeSpaceService_RevokeAgentTokenRequest(src *v1.RevokeAgentTokenRequest) (*space.RevokeAgentTokenRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.RevokeAgentTokenRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.TokenId
		dst.TokenId = v
	}
	return dst, nil
}
func encodeSpaceService_RevokeAgentTokenRequest(src *space.RevokeAgentTokenRequest) (*v1.RevokeAgentTokenRequest, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RevokeAgentTokenRequest)
	{
		v := src.SpaceId
		dst.SpaceId = v
	}
	{
		v := src.TokenId
		dst.TokenId = v
	}
	return dst, nil
}
func decodeSpaceService_RevokeAgentTokenResponse(src *v1.RevokeAgentTokenResponse) (*space.RevokeAgentTokenResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.RevokeAgentTokenResponse)
	return dst, nil
}
func encodeSpaceService_RevokeAgentTokenResponse(src *space.RevokeAgentTokenResponse) (*v1.RevokeAgentTokenResponse, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.RevokeAgentTokenResponse)
	return dst, nil
}
func decodeSpaceService_SpaceInvitation(src *v1.SpaceInvitation) (*space.SpaceInvitation, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.SpaceInvitation)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.InvitedBy
		dst.InvitedBy = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Expires
		dst.Expires = v
	}
	return dst, nil
}
func encodeSpaceService_SpaceInvitation(src *space.SpaceInvitation) (*v1.SpaceInvitation, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SpaceInvitation)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.InvitedBy
		dst.InvitedBy = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Expires
		dst.Expires = v
	}
	return dst, nil
}
func decodeSpaceService_SpaceSummary(src *v1.SpaceSummary) (*space.SpaceSummary, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(space.SpaceSummary)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Members
		dst.Members = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	{
		v := src.Personal
		dst.Personal = v
	}
	{
		v := src.Description
		dst.Description = v
	}
	return dst, nil
}
func encodeSpaceService_SpaceSummary(src *space.SpaceSummary) (*v1.SpaceSummary, error) {
	if src == nil {
		return nil, nil
	}
	dst := new(v1.SpaceSummary)
	{
		v := src.Id
		dst.Id = v
	}
	{
		v := src.Name
		dst.Name = v
	}
	{
		v := src.Role
		dst.Role = v
	}
	{
		v := src.Members
		dst.Members = v
	}
	{
		v := src.Updated
		dst.Updated = v
	}
	{
		v := src.Personal
		dst.Personal = v
	}
	{
		v := src.Description
		dst.Description = v
	}
	return dst, nil
}
func (s *SpaceService) ListDevLetters(ctx context.Context, req *v1.ListDevLettersRequest) (*v1.ListDevLettersResponse, error) {
	input, err := decodeSpaceService_ListDevLettersRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListDevLetters(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ListDevLettersResponse(result)
}
func (s *SpaceService) ForgotPassword(ctx context.Context, req *v1.ForgotPasswordRequest) (*v1.ForgotPasswordResponse, error) {
	input, err := decodeSpaceService_ForgotPasswordRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ForgotPassword(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ForgotPasswordResponse(result)
}
func (s *SpaceService) ResetPassword(ctx context.Context, req *v1.ResetPasswordRequest) (*v1.ResetPasswordResponse, error) {
	input, err := decodeSpaceService_ResetPasswordRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ResetPassword(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ResetPasswordResponse(result)
}
func (s *SpaceService) RegisterAccount(ctx context.Context, req *v1.RegisterAccountRequest) (*v1.RegisterAccountResponse, error) {
	input, err := decodeSpaceService_RegisterAccountRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.RegisterAccount(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_RegisterAccountResponse(result)
}
func (s *SpaceService) LoginAccount(ctx context.Context, req *v1.LoginAccountRequest) (*v1.LoginAccountResponse, error) {
	input, err := decodeSpaceService_LoginAccountRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.LoginAccount(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_LoginAccountResponse(result)
}
func (s *SpaceService) CurrentAccount(ctx context.Context, req *v1.CurrentAccountRequest) (*v1.CurrentAccountResponse, error) {
	input, err := decodeSpaceService_CurrentAccountRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.CurrentAccount(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_CurrentAccountResponse(result)
}
func (s *SpaceService) LogoutAccount(ctx context.Context, req *v1.LogoutAccountRequest) (*v1.LogoutAccountResponse, error) {
	input, err := decodeSpaceService_LogoutAccountRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.LogoutAccount(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_LogoutAccountResponse(result)
}
func (s *SpaceService) ChangePassword(ctx context.Context, req *v1.ChangePasswordRequest) (*v1.ChangePasswordResponse, error) {
	input, err := decodeSpaceService_ChangePasswordRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ChangePassword(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ChangePasswordResponse(result)
}
func (s *SpaceService) ListMembers(ctx context.Context, req *v1.ListMembersRequest) (*v1.ListMembersResponse, error) {
	input, err := decodeSpaceService_ListMembersRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListMembers(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ListMembersResponse(result)
}
func (s *SpaceService) ManageMember(ctx context.Context, req *v1.ManageMemberRequest) (*v1.ManageMemberResponse, error) {
	input, err := decodeSpaceService_ManageMemberRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ManageMember(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ManageMemberResponse(result)
}
func (s *SpaceService) InviteMember(ctx context.Context, req *v1.InviteMemberRequest) (*v1.InviteMemberResponse, error) {
	input, err := decodeSpaceService_InviteMemberRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.InviteMember(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_InviteMemberResponse(result)
}
func (s *SpaceService) AcceptInvitation(ctx context.Context, req *v1.AcceptInvitationRequest) (*v1.AcceptInvitationResponse, error) {
	input, err := decodeSpaceService_AcceptInvitationRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.AcceptInvitation(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_AcceptInvitationResponse(result)
}
func (s *SpaceService) MySpaces(ctx context.Context, req *v1.MySpacesRequest) (*v1.MySpacesResponse, error) {
	input, err := decodeSpaceService_MySpacesRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.MySpaces(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_MySpacesResponse(result)
}
func (s *SpaceService) IssueAgentToken(ctx context.Context, req *v1.IssueAgentTokenRequest) (*v1.IssueAgentTokenResponse, error) {
	input, err := decodeSpaceService_IssueAgentTokenRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.IssueAgentToken(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_IssueAgentTokenResponse(result)
}
func (s *SpaceService) ListAgentTokens(ctx context.Context, req *v1.ListAgentTokensRequest) (*v1.ListAgentTokensResponse, error) {
	input, err := decodeSpaceService_ListAgentTokensRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.ListAgentTokens(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_ListAgentTokensResponse(result)
}
func (s *SpaceService) RevokeAgentToken(ctx context.Context, req *v1.RevokeAgentTokenRequest) (*v1.RevokeAgentTokenResponse, error) {
	input, err := decodeSpaceService_RevokeAgentTokenRequest(req)
	if err != nil {
		return nil, err
	}
	result, err := s.app.RevokeAgentToken(ctx, input)
	if err != nil {
		return nil, err
	}
	return encodeSpaceService_RevokeAgentTokenResponse(result)
}
