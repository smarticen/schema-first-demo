package space

type AcceptInvitationRequest struct {
	Token        string "json:\"token,omitempty\""
	InvitationId string "json:\"invitation_id,omitempty\""
}
type AcceptInvitationResponse struct {
	SpaceId string "json:\"space_id,omitempty\""
	Role    string "json:\"role,omitempty\""
}
type Account struct {
	Email string "json:\"email,omitempty\""
	Name  string "json:\"name,omitempty\""
	Role  string "json:\"role,omitempty\""
}
type AgentToken struct {
	Id       string   "json:\"id,omitempty\""
	Label    string   "json:\"label,omitempty\""
	Scopes   []string "json:\"scopes,omitempty\""
	Expires  int64    "json:\"expires,omitempty\""
	FolderId string   "json:\"folder_id,omitempty\""
}
type ChangePasswordRequest struct {
	Passphrase  string "json:\"passphrase,omitempty\""
	Replacement string "json:\"replacement,omitempty\""
}
type ChangePasswordResponse struct {
}
type CurrentAccountRequest struct {
}
type CurrentAccountResponse struct {
	Account *Account "json:\"account,omitempty\""
}
type DevLetter struct {
	To      string "json:\"to,omitempty\""
	Subject string "json:\"subject,omitempty\""
	Link    string "json:\"link,omitempty\""
}
type ForgotPasswordRequest struct {
	Email string "json:\"email,omitempty\""
}
type ForgotPasswordResponse struct {
}
type InviteMemberRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	Email   string "json:\"email,omitempty\""
	Role    string "json:\"role,omitempty\""
}
type InviteMemberResponse struct {
	InvitationId string "json:\"invitation_id,omitempty\""
	Token        string "json:\"token,omitempty\""
}
type IssueAgentTokenRequest struct {
	SpaceId  string   "json:\"space_id,omitempty\""
	Label    string   "json:\"label,omitempty\""
	Scopes   []string "json:\"scopes,omitempty\""
	FolderId string   "json:\"folder_id,omitempty\""
}
type IssueAgentTokenResponse struct {
	TokenId      string "json:\"token_id,omitempty\""
	TokenPreview string "json:\"token_preview,omitempty\""
	Token        string "json:\"token,omitempty\""
}
type ListAgentTokensRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
}
type ListAgentTokensResponse struct {
	Tokens []*AgentToken "json:\"tokens,omitempty\""
}
type ListDevLettersRequest struct {
}
type ListDevLettersResponse struct {
	Letters []*DevLetter "json:\"letters,omitempty\""
}
type ListMembersRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
}
type ListMembersResponse struct {
	Members []*Member "json:\"members,omitempty\""
	Role    string    "json:\"role,omitempty\""
}
type LoginAccountRequest struct {
	Email      string "json:\"email,omitempty\""
	Passphrase string "json:\"passphrase,omitempty\""
}
type LoginAccountResponse struct {
	Account *Account "json:\"account,omitempty\""
}
type LogoutAccountRequest struct {
}
type LogoutAccountResponse struct {
}
type ManageMemberRequest struct {
	SpaceId      string "json:\"space_id,omitempty\""
	Email        string "json:\"email,omitempty\""
	Role         string "json:\"role,omitempty\""
	Action       string "json:\"action,omitempty\""
	InvitationId string "json:\"invitation_id,omitempty\""
}
type ManageMemberResponse struct {
}
type Member struct {
	Email        string "json:\"email,omitempty\""
	Name         string "json:\"name,omitempty\""
	Role         string "json:\"role,omitempty\""
	InvitationId string "json:\"invitation_id,omitempty\""
}
type MySpacesRequest struct {
}
type MySpacesResponse struct {
	Spaces      []*SpaceSummary    "json:\"spaces,omitempty\""
	Invitations []*SpaceInvitation "json:\"invitations,omitempty\""
}
type RegisterAccountRequest struct {
	Email      string "json:\"email,omitempty\""
	Name       string "json:\"name,omitempty\""
	Passphrase string "json:\"passphrase,omitempty\""
}
type RegisterAccountResponse struct {
	Account *Account "json:\"account,omitempty\""
}
type ResetPasswordRequest struct {
	Token       string "json:\"token,omitempty\""
	Replacement string "json:\"replacement,omitempty\""
}
type ResetPasswordResponse struct {
}
type RevokeAgentTokenRequest struct {
	SpaceId string "json:\"space_id,omitempty\""
	TokenId string "json:\"token_id,omitempty\""
}
type RevokeAgentTokenResponse struct {
}
type SpaceInvitation struct {
	Id        string "json:\"id,omitempty\""
	Name      string "json:\"name,omitempty\""
	InvitedBy string "json:\"invited_by,omitempty\""
	Role      string "json:\"role,omitempty\""
	Expires   int64  "json:\"expires,omitempty\""
}
type SpaceSummary struct {
	Id          string "json:\"id,omitempty\""
	Name        string "json:\"name,omitempty\""
	Role        string "json:\"role,omitempty\""
	Members     int32  "json:\"members,omitempty\""
	Updated     string "json:\"updated,omitempty\""
	Personal    bool   "json:\"personal,omitempty\""
	Description string "json:\"description,omitempty\""
}
