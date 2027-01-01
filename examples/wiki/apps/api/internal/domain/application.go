package domain

import (
	context "context"
	slog "log/slog"
	http "net/http"
	url "net/url"
	time "time"

	"example.com/wiki/internal/aipquery"
	meta_schema "example.com/wiki/internal/domain/contracts/meta_schema"
	refresh "example.com/wiki/internal/domain/contracts/refresh"
	retrieval "example.com/wiki/internal/domain/contracts/retrieval"
	source "example.com/wiki/internal/domain/contracts/source"
	space "example.com/wiki/internal/domain/contracts/space"
	wiki_page "example.com/wiki/internal/domain/contracts/wiki_page"
	uuid "github.com/google/uuid"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
)

type Application interface {
	PersonalReadingLists
	ListDevLetters(context.Context, *space.ListDevLettersRequest) (*space.ListDevLettersResponse, error)
	ForgotPassword(context.Context, *space.ForgotPasswordRequest) (*space.ForgotPasswordResponse, error)
	ResetPassword(context.Context, *space.ResetPasswordRequest) (*space.ResetPasswordResponse, error)
	RegisterAccount(context.Context, *space.RegisterAccountRequest) (*space.RegisterAccountResponse, error)
	LoginAccount(context.Context, *space.LoginAccountRequest) (*space.LoginAccountResponse, error)
	CurrentAccount(context.Context, *space.CurrentAccountRequest) (*space.CurrentAccountResponse, error)
	LogoutAccount(context.Context, *space.LogoutAccountRequest) (*space.LogoutAccountResponse, error)
	ChangePassword(context.Context, *space.ChangePasswordRequest) (*space.ChangePasswordResponse, error)
	ListMembers(context.Context, *space.ListMembersRequest) (*space.ListMembersResponse, error)
	ManageMember(context.Context, *space.ManageMemberRequest) (*space.ManageMemberResponse, error)
	InviteMember(context.Context, *space.InviteMemberRequest) (*space.InviteMemberResponse, error)
	AcceptInvitation(context.Context, *space.AcceptInvitationRequest) (*space.AcceptInvitationResponse, error)
	MySpaces(context.Context, *space.MySpacesRequest) (*space.MySpacesResponse, error)
	IssueAgentToken(context.Context, *space.IssueAgentTokenRequest) (*space.IssueAgentTokenResponse, error)
	ListAgentTokens(context.Context, *space.ListAgentTokensRequest) (*space.ListAgentTokensResponse, error)
	RevokeAgentToken(context.Context, *space.RevokeAgentTokenRequest) (*space.RevokeAgentTokenResponse, error)
	InspectGovernance(context.Context, *meta_schema.InspectGovernanceRequest) (*meta_schema.InspectGovernanceResponse, error)
	PreviewEvolution(context.Context, *meta_schema.PreviewEvolutionRequest) (*meta_schema.SchemaChange, error)
	RetireSchema(context.Context, *meta_schema.RetireSchemaRequest) (*meta_schema.SchemaChange, error)
	ComputeSchemaDiff(context.Context, *meta_schema.ComputeSchemaDiffRequest) (*meta_schema.ComputeSchemaDiffResponse, error)
	TriggerRefresh(context.Context, *refresh.TriggerRefreshRequest) (*refresh.TriggerRefreshResponse, error)
	ListRefreshRuns(context.Context, *refresh.ListRefreshRunsRequest) (*refresh.ListRefreshRunsResponse, error)
	RetryFailedItems(context.Context, *refresh.RetryFailedItemsRequest) (*refresh.RetryFailedItemsResponse, error)
	SyncSource(context.Context, *source.SyncSourceRequest) (*source.SyncSourceResponse, error)
	ClassifyDocument(context.Context, *source.ClassifyDocumentRequest) (*source.ClassifyDocumentResponse, error)
	DescribeConnector(context.Context, *source.DescribeConnectorRequest) (*source.DescribeConnectorResponse, error)
	PreviewWithdrawal(context.Context, *source.PreviewWithdrawalRequest) (*source.PreviewWithdrawalResponse, error)
	ReadPublishedPage(context.Context, *wiki_page.ReadPublishedPageRequest) (*wiki_page.WikiPage, error)
	BrowseDirectory(context.Context, *wiki_page.BrowseDirectoryRequest) (*wiki_page.BrowseDirectoryResponse, error)
	ListLibrary(context.Context, *wiki_page.ListLibraryRequest) (*wiki_page.ListLibraryResponse, error)
	SaveLibraryItem(context.Context, *wiki_page.SaveLibraryItemRequest) (*wiki_page.SaveLibraryItemResponse, error)
	UploadDocument(context.Context, *wiki_page.UploadDocumentRequest) (*wiki_page.UploadDocumentResponse, error)
	WriteCase(context.Context, *wiki_page.WriteCaseRequest) (*wiki_page.WriteCaseResponse, error)
	ListCaseReviews(context.Context, *wiki_page.ListCaseReviewsRequest) (*wiki_page.ListCaseReviewsResponse, error)
	ReviewCase(context.Context, *wiki_page.ReviewCaseRequest) (*wiki_page.ReviewCaseResponse, error)
	DocumentStatus(context.Context, *wiki_page.DocumentStatusRequest) (*wiki_page.DocumentStatusResponse, error)
	SaveCompleteDocument(context.Context, *wiki_page.SaveCompleteDocumentRequest) (*wiki_page.SaveCompleteDocumentResponse, error)
	SyncDocument(context.Context, *wiki_page.SyncDocumentRequest) (*wiki_page.SyncDocumentResponse, error)
	SpaceGraph(context.Context, *wiki_page.SpaceGraphRequest) (*wiki_page.SpaceGraphResponse, error)
	GetPageGraph(context.Context, *wiki_page.GetPageGraphRequest) (*wiki_page.GetPageGraphResponse, error)
	ReviewEntry(context.Context, *wiki_page.ReviewEntryRequest) (*wiki_page.ReviewEntryResponse, error)
	SearchKnowledge(context.Context, *retrieval.SearchKnowledgeRequest) (*retrieval.SearchKnowledgeResponse, error)
	ReadRawSource(context.Context, *retrieval.ReadRawSourceRequest) (*retrieval.ReadRawSourceResponse, error)
	GetRawFile(context.Context, *retrieval.GetRawFileRequest) (*retrieval.GetRawFileResponse, error)
	GetRawAsset(context.Context, *retrieval.GetRawAssetRequest) (*retrieval.GetRawAssetResponse, error)
	ShareMedia(context.Context, *retrieval.ShareMediaRequest) (*retrieval.ShareMediaResponse, error)
	BeforeCreateSpace(context.Context, *Space) error
	AfterCreateSpace(context.Context, *Space) error
	BeforeListSpaces(context.Context, *aipquery.ListOptions) (context.Context, error)
	AfterListSpaces(context.Context, []*Space) error
	BeforeUpdateSpace(context.Context, *Space) error
	BeforeDeleteSpace(context.Context, uuid.UUID) (context.Context, error)
	BeforeCreateMetaSchema(context.Context, *MetaSchema) error
	BeforeUpdateMetaSchema(context.Context, *MetaSchema) error
	BeforeDeleteMetaSchema(context.Context, uuid.UUID) (context.Context, error)
	AfterDeleteMetaSchema(context.Context, uuid.UUID) error
	BeforeCreateSource(context.Context, *Source) error
	AfterGetSource(context.Context, *Source) error
	BeforeListSources(context.Context, *aipquery.ListOptions) (context.Context, error)
	BeforeUpdateSource(context.Context, *Source) error
	BeforeDeleteSource(context.Context, uuid.UUID) (context.Context, error)
	AfterDeleteSource(context.Context, uuid.UUID) error
	BeforeCreateWikiPage(context.Context, *WikiPage) error
	AfterGetWikiPage(context.Context, *WikiPage) error
	BeforeListWikiPages(context.Context, *aipquery.ListOptions) (context.Context, error)
	AfterListWikiPages(context.Context, []*WikiPage) error
	BeforeUpdateWikiPage(context.Context, *WikiPage) error
	Principal(context.Context) (string, []string, []string, []string, error)
	Authenticate(context.Context, protoreflect.Message, string, string) (context.Context, error)
	Download(context.Context, url.Values) ([]byte, string, string, error)
	AuthorizeDownload(context.Context, url.Values, string, string) (context.Context, error)
	CheckDownload(context.Context, url.Values) error
	Tick(context.Context, time.Time, *slog.Logger)
	CheckContentDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckPermissionDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckHomeDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckAccountDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckTokenDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckRoomDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckInboxDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckLibraryDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	CheckCaseDelivery(context.Context, protoreflect.Message, protoreflect.Message) error
	Collaboration() http.Handler
}

// RPCInfo describes the declared endpoint. CRUDRole selects object-based scope
// resolution. Member-specific operations take the space from the request.
type RPCInfo struct {
	Method, Resource, CRUDRole, ScopeField string
	Input                                  protoreflect.FullName
	Public                                 bool
}
type rpcOperationKey struct{}

func WithRPCOperation(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, rpcOperationKey{}, path)
}

var rpcByPath = map[string]RPCInfo{
	"/wiki.v1.WikiService/CreateReadingList":     {Method: "CreateReadingList", Input: "wiki.v1.CreateReadingListRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/wiki.v1.WikiService/GetReadingList":        {Method: "GetReadingList", Input: "wiki.v1.GetReadingListRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/wiki.v1.WikiService/ListReadingLists":      {Method: "ListReadingLists", Input: "wiki.v1.ListReadingListsRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/wiki.v1.WikiService/UpdateReadingList":     {Method: "UpdateReadingList", Input: "wiki.v1.UpdateReadingListRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/wiki.v1.WikiService/DeleteReadingList":     {Method: "DeleteReadingList", Input: "wiki.v1.DeleteReadingListRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/wiki.v1.WikiService/ChangeReadingListPage": {Method: "ChangeReadingListPage", Input: "wiki.v1.ChangeReadingListPageRequest", Resource: "reading_list", ScopeField: "space_id"},
	"/space.v1.SpaceService/ListDevLetters": {Method: "ListDevLetters", Input: "space.v1.ListDevLettersRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: true,
	},
	"/space.v1.SpaceService/ForgotPassword": {Method: "ForgotPassword", Input: "space.v1.ForgotPasswordRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: true,
	},
	"/space.v1.SpaceService/ResetPassword": {Method: "ResetPassword", Input: "space.v1.ResetPasswordRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: true,
	},
	"/space.v1.SpaceService/RegisterAccount": {Method: "RegisterAccount", Input: "space.v1.RegisterAccountRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: true,
	},
	"/space.v1.SpaceService/LoginAccount": {Method: "LoginAccount", Input: "space.v1.LoginAccountRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: true,
	},
	"/space.v1.SpaceService/CurrentAccount": {Method: "CurrentAccount", Input: "space.v1.CurrentAccountRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/LogoutAccount": {Method: "LogoutAccount", Input: "space.v1.LogoutAccountRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/ChangePassword": {Method: "ChangePassword", Input: "space.v1.ChangePasswordRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/ListMembers": {Method: "ListMembers", Input: "space.v1.ListMembersRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/space.v1.SpaceService/ManageMember": {Method: "ManageMember", Input: "space.v1.ManageMemberRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/space.v1.SpaceService/CreateSpace": {Method: "CreateSpace", Input: "space.v1.CreateSpaceRequest",
		Resource: "space", CRUDRole: "create",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/GetSpace": {Method: "GetSpace", Input: "space.v1.GetSpaceRequest",
		Resource: "space", CRUDRole: "get",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/ListSpaces": {Method: "ListSpaces", Input: "space.v1.ListSpacesRequest",
		Resource: "space", CRUDRole: "list",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/UpdateSpace": {Method: "UpdateSpace", Input: "space.v1.UpdateSpaceRequest",
		Resource: "space", CRUDRole: "update",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/DeleteSpace": {Method: "DeleteSpace", Input: "space.v1.DeleteSpaceRequest",
		Resource: "space", CRUDRole: "delete",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/InviteMember": {Method: "InviteMember", Input: "space.v1.InviteMemberRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/space.v1.SpaceService/AcceptInvitation": {Method: "AcceptInvitation", Input: "space.v1.AcceptInvitationRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/MySpaces": {Method: "MySpaces", Input: "space.v1.MySpacesRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/space.v1.SpaceService/IssueAgentToken": {Method: "IssueAgentToken", Input: "space.v1.IssueAgentTokenRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/space.v1.SpaceService/ListAgentTokens": {Method: "ListAgentTokens", Input: "space.v1.ListAgentTokensRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/space.v1.SpaceService/RevokeAgentToken": {Method: "RevokeAgentToken", Input: "space.v1.RevokeAgentTokenRequest",
		Resource: "space", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/CreateMetaSchema": {Method: "CreateMetaSchema", Input: "metaschema.v1.CreateMetaSchemaRequest",
		Resource: "meta_schema", CRUDRole: "create",
		ScopeField: "meta_schema.space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/GetMetaSchema": {Method: "GetMetaSchema", Input: "metaschema.v1.GetMetaSchemaRequest",
		Resource: "meta_schema", CRUDRole: "get",
		ScopeField: "", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/ListMetaSchemas": {Method: "ListMetaSchemas", Input: "metaschema.v1.ListMetaSchemasRequest",
		Resource: "meta_schema", CRUDRole: "list",
		ScopeField: "space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/UpdateMetaSchema": {Method: "UpdateMetaSchema", Input: "metaschema.v1.UpdateMetaSchemaRequest",
		Resource: "meta_schema", CRUDRole: "update",
		ScopeField: "meta_schema.space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/DeleteMetaSchema": {Method: "DeleteMetaSchema", Input: "metaschema.v1.DeleteMetaSchemaRequest",
		Resource: "meta_schema", CRUDRole: "delete",
		ScopeField: "", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/InspectGovernance": {Method: "InspectGovernance", Input: "metaschema.v1.InspectGovernanceRequest",
		Resource: "meta_schema", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/PreviewEvolution": {Method: "PreviewEvolution", Input: "metaschema.v1.PreviewEvolutionRequest",
		Resource: "meta_schema", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/RetireSchema": {Method: "RetireSchema", Input: "metaschema.v1.RetireSchemaRequest",
		Resource: "meta_schema", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/metaschema.v1.MetaSchemaService/ComputeSchemaDiff": {Method: "ComputeSchemaDiff", Input: "metaschema.v1.ComputeSchemaDiffRequest",
		Resource: "meta_schema", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/refresh.v1.RefreshService/TriggerRefresh": {Method: "TriggerRefresh", Input: "refresh.v1.TriggerRefreshRequest",
		ScopeField: "space_id", Public: false,
	},
	"/refresh.v1.RefreshService/ListRefreshRuns": {Method: "ListRefreshRuns", Input: "refresh.v1.ListRefreshRunsRequest",
		ScopeField: "space_id", Public: false,
	},
	"/refresh.v1.RefreshService/RetryFailedItems": {Method: "RetryFailedItems", Input: "refresh.v1.RetryFailedItemsRequest",
		ScopeField: "", Public: false,
	},
	"/source.v1.SourceService/CreateSource": {Method: "CreateSource", Input: "source.v1.CreateSourceRequest",
		Resource: "source", CRUDRole: "create",
		ScopeField: "source.space_id", Public: false,
	},
	"/source.v1.SourceService/GetSource": {Method: "GetSource", Input: "source.v1.GetSourceRequest",
		Resource: "source", CRUDRole: "get",
		ScopeField: "", Public: false,
	},
	"/source.v1.SourceService/ListSources": {Method: "ListSources", Input: "source.v1.ListSourcesRequest",
		Resource: "source", CRUDRole: "list",
		ScopeField: "space_id", Public: false,
	},
	"/source.v1.SourceService/UpdateSource": {Method: "UpdateSource", Input: "source.v1.UpdateSourceRequest",
		Resource: "source", CRUDRole: "update",
		ScopeField: "source.space_id", Public: false,
	},
	"/source.v1.SourceService/DeleteSource": {Method: "DeleteSource", Input: "source.v1.DeleteSourceRequest",
		Resource: "source", CRUDRole: "delete",
		ScopeField: "", Public: false,
	},
	"/source.v1.SourceService/SyncSource": {Method: "SyncSource", Input: "source.v1.SyncSourceRequest",
		Resource: "source", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/source.v1.SourceService/ClassifyDocument": {Method: "ClassifyDocument", Input: "source.v1.ClassifyDocumentRequest",
		Resource: "source", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/source.v1.SourceService/DescribeConnector": {Method: "DescribeConnector", Input: "source.v1.DescribeConnectorRequest",
		Resource: "source", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/source.v1.SourceService/PreviewWithdrawal": {Method: "PreviewWithdrawal", Input: "source.v1.PreviewWithdrawalRequest",
		Resource: "source", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/CreateWikiPage": {Method: "CreateWikiPage", Input: "wiki.v1.CreateWikiPageRequest",
		Resource: "wiki_page", CRUDRole: "create",
		ScopeField: "wiki_page.space_id", Public: false,
	},
	"/wiki.v1.WikiService/GetWikiPage": {Method: "GetWikiPage", Input: "wiki.v1.GetWikiPageRequest",
		Resource: "wiki_page", CRUDRole: "get",
		ScopeField: "", Public: false,
	},
	"/wiki.v1.WikiService/ListWikiPages": {Method: "ListWikiPages", Input: "wiki.v1.ListWikiPagesRequest",
		Resource: "wiki_page", CRUDRole: "list",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/UpdateWikiPage": {Method: "UpdateWikiPage", Input: "wiki.v1.UpdateWikiPageRequest",
		Resource: "wiki_page", CRUDRole: "update",
		ScopeField: "wiki_page.space_id", Public: false,
	},
	"/wiki.v1.WikiService/DeleteWikiPage": {Method: "DeleteWikiPage", Input: "wiki.v1.DeleteWikiPageRequest",
		Resource: "wiki_page", CRUDRole: "delete",
		ScopeField: "", Public: false,
	},
	"/wiki.v1.WikiService/ReadPublishedPage": {Method: "ReadPublishedPage", Input: "wiki.v1.ReadPublishedPageRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/BrowseDirectory": {Method: "BrowseDirectory", Input: "wiki.v1.BrowseDirectoryRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/ListLibrary": {Method: "ListLibrary", Input: "wiki.v1.ListLibraryRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/SaveLibraryItem": {Method: "SaveLibraryItem", Input: "wiki.v1.SaveLibraryItemRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/UploadDocument": {Method: "UploadDocument", Input: "wiki.v1.UploadDocumentRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/WriteCase": {Method: "WriteCase", Input: "wiki.v1.WriteCaseRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/ListCaseReviews": {Method: "ListCaseReviews", Input: "wiki.v1.ListCaseReviewsRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/ReviewCase": {Method: "ReviewCase", Input: "wiki.v1.ReviewCaseRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/DocumentStatus": {Method: "DocumentStatus", Input: "wiki.v1.DocumentStatusRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/SaveCompleteDocument": {Method: "SaveCompleteDocument", Input: "wiki.v1.SaveCompleteDocumentRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/SyncDocument": {Method: "SyncDocument", Input: "wiki.v1.SyncDocumentRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/SpaceGraph": {Method: "SpaceGraph", Input: "wiki.v1.SpaceGraphRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/wiki.v1.WikiService/GetPageGraph": {Method: "GetPageGraph", Input: "wiki.v1.GetPageGraphRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "", Public: false,
	},
	"/wiki.v1.WikiService/ReviewEntry": {Method: "ReviewEntry", Input: "wiki.v1.ReviewEntryRequest",
		Resource: "wiki_page", CRUDRole: "",
		ScopeField: "space_id", Public: false,
	},
	"/retrieval.v1.RetrievalService/SearchKnowledge": {Method: "SearchKnowledge", Input: "retrieval.v1.SearchKnowledgeRequest",
		ScopeField: "space_id", Public: false,
	},
	"/retrieval.v1.RetrievalService/ReadRawSource": {Method: "ReadRawSource", Input: "retrieval.v1.ReadRawSourceRequest",
		ScopeField: "space_id", Public: false,
	},
	"/retrieval.v1.RetrievalService/GetRawFile": {Method: "GetRawFile", Input: "retrieval.v1.GetRawFileRequest",
		ScopeField: "space_id", Public: false,
	},
	"/retrieval.v1.RetrievalService/GetRawAsset": {Method: "GetRawAsset", Input: "retrieval.v1.GetRawAssetRequest",
		ScopeField: "space_id", Public: false,
	},
	"/retrieval.v1.RetrievalService/ShareMedia": {Method: "ShareMedia", Input: "retrieval.v1.ShareMediaRequest",
		ScopeField: "space_id", Public: false,
	},
}

// LookupRPC rejects missing, mismatched and unknown transport operations.
// Direct calls with no transport may only use an unambiguous input type.
func LookupRPC(ctx context.Context, input protoreflect.FullName) (RPCInfo, bool) {
	if path, bound := ctx.Value(rpcOperationKey{}).(string); bound {
		op, ok := rpcByPath[path]
		if !ok || op.Input != input {
			return RPCInfo{}, false
		}
		return op, true
	}
	var result RPCInfo
	for _, op := range rpcByPath {
		if op.Input == input {
			if result.Method != "" {
				return RPCInfo{}, false
			}
			result = op
		}
	}
	return result, result.Method != ""
}
func OperationDeliveryGuard(app Application, operation string) func(context.Context, protoreflect.Message, protoreflect.Message) error {
	switch operation {
	case "/metaschema.v1.MetaSchemaService/ComputeSchemaDiff":
		return app.CheckContentDelivery
	case "/metaschema.v1.MetaSchemaService/GetMetaSchema":
		return app.CheckPermissionDelivery
	case "/metaschema.v1.MetaSchemaService/InspectGovernance":
		return app.CheckContentDelivery
	case "/metaschema.v1.MetaSchemaService/ListMetaSchemas":
		return app.CheckPermissionDelivery
	case "/metaschema.v1.MetaSchemaService/PreviewEvolution":
		return app.CheckContentDelivery
	case "/refresh.v1.RefreshService/ListRefreshRuns":
		return app.CheckContentDelivery
	case "/retrieval.v1.RetrievalService/GetRawAsset":
		return app.CheckContentDelivery
	case "/retrieval.v1.RetrievalService/GetRawFile":
		return app.CheckContentDelivery
	case "/retrieval.v1.RetrievalService/ReadRawSource":
		return app.CheckContentDelivery
	case "/retrieval.v1.RetrievalService/SearchKnowledge":
		return app.CheckContentDelivery
	case "/source.v1.SourceService/DescribeConnector":
		return app.CheckContentDelivery
	case "/source.v1.SourceService/GetSource":
		return app.CheckContentDelivery
	case "/source.v1.SourceService/ListSources":
		return app.CheckContentDelivery
	case "/source.v1.SourceService/PreviewWithdrawal":
		return app.CheckContentDelivery
	case "/space.v1.SpaceService/AcceptInvitation":
		return app.CheckHomeDelivery
	case "/space.v1.SpaceService/CurrentAccount":
		return app.CheckAccountDelivery
	case "/space.v1.SpaceService/GetSpace":
		return app.CheckPermissionDelivery
	case "/space.v1.SpaceService/IssueAgentToken":
		return app.CheckTokenDelivery
	case "/space.v1.SpaceService/ListAgentTokens":
		return app.CheckPermissionDelivery
	case "/space.v1.SpaceService/ListMembers":
		return app.CheckPermissionDelivery
	case "/space.v1.SpaceService/ListSpaces":
		return app.CheckHomeDelivery
	case "/space.v1.SpaceService/MySpaces":
		return app.CheckHomeDelivery
	case "/wiki.v1.WikiService/GetReadingList", "/wiki.v1.WikiService/CreateReadingList",
		"/wiki.v1.WikiService/UpdateReadingList", "/wiki.v1.WikiService/ChangeReadingListPage":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/ListReadingLists", "/wiki.v1.WikiService/DeleteReadingList":
		return app.CheckPermissionDelivery
	case "/wiki.v1.WikiService/BrowseDirectory":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/DocumentStatus":
		return app.CheckRoomDelivery
	case "/wiki.v1.WikiService/GetPageGraph":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/GetWikiPage":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/ListCaseReviews":
		return app.CheckInboxDelivery
	case "/wiki.v1.WikiService/ListLibrary":
		return app.CheckLibraryDelivery
	case "/wiki.v1.WikiService/ListWikiPages":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/ReadPublishedPage":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/ReviewCase":
		return app.CheckPermissionDelivery
	case "/wiki.v1.WikiService/SaveCompleteDocument":
		return app.CheckRoomDelivery
	case "/wiki.v1.WikiService/SpaceGraph":
		return app.CheckContentDelivery
	case "/wiki.v1.WikiService/SyncDocument":
		return app.CheckRoomDelivery
	case "/wiki.v1.WikiService/WriteCase":
		return app.CheckCaseDelivery
	}
	return nil
}
func CheckOperationDelivery(ctx context.Context, app Application, operation string, request, reply protoreflect.Message) error {
	if guard := OperationDeliveryGuard(app, operation); guard != nil {
		return guard(ctx, request, reply)
	}
	return nil
}

const CollaborationPrefix = "/live/"
const SessionCookieName = "wiki_session"

type SessionState struct {
	Token   string
	Changed bool
}
type sessionKey struct{}

func WithSession(ctx context.Context, state *SessionState) context.Context {
	return context.WithValue(ctx, sessionKey{}, state)
}
func Session(ctx context.Context) *SessionState {
	state, _ := ctx.Value(sessionKey{}).(*SessionState)
	return state
}
