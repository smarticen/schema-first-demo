package server

import (
	"sync"

	"buf.build/go/protovalidate"
	metaschemav1 "example.com/wiki/api/metaschema/v1"
	refreshv1 "example.com/wiki/api/refresh/v1"
	embeddingindexv1 "example.com/wiki/api/retrieval/v1"
	sourcev1 "example.com/wiki/api/source/v1"
	spacev1 "example.com/wiki/api/space/v1"
	wikipagev1 "example.com/wiki/api/wiki/v1"
	"example.com/wiki/internal/apphost"
	"google.golang.org/protobuf/proto"
	updatepb "google.golang.org/protobuf/types/known/fieldmaskpb"
)

// NewProtoValidator precompiles the buf.validate rules declared on every public RPC request message.
func NewProtoValidator() (protovalidate.Validator, error) {
	return compiledValidator()
}

var compiledValidator = sync.OnceValues(func() (protovalidate.Validator, error) {
	return protovalidate.New(
		protovalidate.WithMessages(
			&spacev1.ListDevLettersRequest{},
			&spacev1.ForgotPasswordRequest{},
			&spacev1.ResetPasswordRequest{},
			&spacev1.RegisterAccountRequest{},
			&spacev1.LoginAccountRequest{},
			&spacev1.CurrentAccountRequest{},
			&spacev1.LogoutAccountRequest{},
			&spacev1.ChangePasswordRequest{},
			&spacev1.ListMembersRequest{},
			&spacev1.ManageMemberRequest{},
			&spacev1.CreateSpaceRequest{},
			&spacev1.GetSpaceRequest{},
			&spacev1.ListSpacesRequest{},
			&spacev1.UpdateSpaceRequest{},
			&spacev1.DeleteSpaceRequest{},
			&spacev1.InviteMemberRequest{},
			&spacev1.AcceptInvitationRequest{},
			&spacev1.MySpacesRequest{},
			&spacev1.IssueAgentTokenRequest{},
			&spacev1.ListAgentTokensRequest{},
			&spacev1.RevokeAgentTokenRequest{},
			&metaschemav1.CreateMetaSchemaRequest{},
			&metaschemav1.GetMetaSchemaRequest{},
			&metaschemav1.ListMetaSchemasRequest{},
			&metaschemav1.UpdateMetaSchemaRequest{},
			&metaschemav1.DeleteMetaSchemaRequest{},
			&metaschemav1.InspectGovernanceRequest{},
			&metaschemav1.PreviewEvolutionRequest{},
			&metaschemav1.RetireSchemaRequest{},
			&metaschemav1.ComputeSchemaDiffRequest{},
			&refreshv1.TriggerRefreshRequest{},
			&refreshv1.ListRefreshRunsRequest{},
			&refreshv1.RetryFailedItemsRequest{},
			&sourcev1.CreateSourceRequest{},
			&sourcev1.GetSourceRequest{},
			&sourcev1.ListSourcesRequest{},
			&sourcev1.UpdateSourceRequest{},
			&sourcev1.DeleteSourceRequest{},
			&sourcev1.SyncSourceRequest{},
			&sourcev1.ClassifyDocumentRequest{},
			&sourcev1.DescribeConnectorRequest{},
			&sourcev1.PreviewWithdrawalRequest{},
			&wikipagev1.CreateWikiPageRequest{},
			&wikipagev1.GetWikiPageRequest{},
			&wikipagev1.ListWikiPagesRequest{},
			&wikipagev1.UpdateWikiPageRequest{},
			&wikipagev1.DeleteWikiPageRequest{},
			&wikipagev1.ReadPublishedPageRequest{},
			&wikipagev1.BrowseDirectoryRequest{},
			&wikipagev1.ListLibraryRequest{},
			&wikipagev1.SaveLibraryItemRequest{},
			&wikipagev1.UploadDocumentRequest{},
			&wikipagev1.WriteCaseRequest{},
			&wikipagev1.ListCaseReviewsRequest{},
			&wikipagev1.ReviewCaseRequest{},
			&wikipagev1.DocumentStatusRequest{},
			&wikipagev1.SaveCompleteDocumentRequest{},
			&wikipagev1.SyncDocumentRequest{},
			&wikipagev1.SpaceGraphRequest{},
			&wikipagev1.GetPageGraphRequest{},
			&wikipagev1.ReviewEntryRequest{},
			&embeddingindexv1.SearchKnowledgeRequest{},
			&embeddingindexv1.ReadRawSourceRequest{},
			&embeddingindexv1.GetRawFileRequest{},
			&embeddingindexv1.GetRawAssetRequest{},
			&embeddingindexv1.ShareMediaRequest{},
		),
		protovalidate.WithDisableLazy(),
		protovalidate.WithFailFast(),
	)
})

// REQUIRED on the request envelope and identity always applies. Only
// selected resource fields participate in a partial update. Protovalidate
// still evaluates the complete request, including application CEL rules.
func validateRequired(msg proto.Message) error {
	var mask *updatepb.FieldMask
	var field string
	switch request := msg.(type) {
	case *spacev1.UpdateSpaceRequest:
		field, mask = "space", request.GetUpdateMask()
	case *sourcev1.UpdateSourceRequest:
		field, mask = "source", request.GetUpdateMask()
	}
	return apphost.RequiredFields(msg, field, mask)
}

var validatePolicyRequest = apphost.PolicyCheck(NewProtoValidator, validateRequired)
