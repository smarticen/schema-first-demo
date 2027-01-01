package server

import (
	wikiv1 "example.com/wiki/api/wiki/v1"
	"github.com/go-kratos/kratos/v3/transport/http"
)

func (r *Registrar) registerConnect(srv *http.Server) {
	routes := srv.Route("/rpc")

	connectUnary(routes, "/space.v1.SpaceService/ListDevLetters", r.space.ListDevLetters)

	connectUnary(routes, "/space.v1.SpaceService/ForgotPassword", r.space.ForgotPassword)

	connectUnary(routes, "/space.v1.SpaceService/ResetPassword", r.space.ResetPassword)

	connectUnary(routes, "/space.v1.SpaceService/RegisterAccount", r.space.RegisterAccount)

	connectUnary(routes, "/space.v1.SpaceService/LoginAccount", r.space.LoginAccount)

	connectUnary(routes, "/space.v1.SpaceService/CurrentAccount", r.space.CurrentAccount)

	connectUnary(routes, "/space.v1.SpaceService/LogoutAccount", r.space.LogoutAccount)

	connectUnary(routes, "/space.v1.SpaceService/ChangePassword", r.space.ChangePassword)

	connectUnary(routes, "/space.v1.SpaceService/ListMembers", r.space.ListMembers)

	connectUnary(routes, "/space.v1.SpaceService/ManageMember", r.space.ManageMember)

	connectUnary(routes, "/space.v1.SpaceService/CreateSpace", r.space.CreateSpace)

	connectUnary(routes, "/space.v1.SpaceService/GetSpace", r.space.GetSpace)

	connectUnary(routes, "/space.v1.SpaceService/ListSpaces", r.space.ListSpaces)

	connectUnary(routes, "/space.v1.SpaceService/UpdateSpace", r.space.UpdateSpace)

	connectUnary(routes, "/space.v1.SpaceService/DeleteSpace", r.space.DeleteSpace)

	connectUnary(routes, "/space.v1.SpaceService/InviteMember", r.space.InviteMember)

	connectUnary(routes, "/space.v1.SpaceService/AcceptInvitation", r.space.AcceptInvitation)

	connectUnary(routes, "/space.v1.SpaceService/MySpaces", r.space.MySpaces)

	connectUnary(routes, "/space.v1.SpaceService/IssueAgentToken", r.space.IssueAgentToken)

	connectUnary(routes, "/space.v1.SpaceService/ListAgentTokens", r.space.ListAgentTokens)

	connectUnary(routes, "/space.v1.SpaceService/RevokeAgentToken", r.space.RevokeAgentToken)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/CreateMetaSchema", r.meta_schema.CreateMetaSchema)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/GetMetaSchema", r.meta_schema.GetMetaSchema)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/ListMetaSchemas", r.meta_schema.ListMetaSchemas)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/UpdateMetaSchema", r.meta_schema.UpdateMetaSchema)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/DeleteMetaSchema", r.meta_schema.DeleteMetaSchema)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/InspectGovernance", r.meta_schema.InspectGovernance)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/PreviewEvolution", r.meta_schema.PreviewEvolution)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/RetireSchema", r.meta_schema.RetireSchema)

	connectUnary(routes, "/metaschema.v1.MetaSchemaService/ComputeSchemaDiff", r.meta_schema.ComputeSchemaDiff)

	connectUnary(routes, "/refresh.v1.RefreshService/TriggerRefresh", r.refresh.TriggerRefresh)

	connectUnary(routes, "/refresh.v1.RefreshService/ListRefreshRuns", r.refresh.ListRefreshRuns)

	connectUnary(routes, "/refresh.v1.RefreshService/RetryFailedItems", r.refresh.RetryFailedItems)

	connectUnary(routes, "/source.v1.SourceService/CreateSource", r.source.CreateSource)

	connectUnary(routes, "/source.v1.SourceService/GetSource", r.source.GetSource)

	connectUnary(routes, "/source.v1.SourceService/ListSources", r.source.ListSources)

	connectUnary(routes, "/source.v1.SourceService/UpdateSource", r.source.UpdateSource)

	connectUnary(routes, "/source.v1.SourceService/DeleteSource", r.source.DeleteSource)

	connectUnary(routes, "/source.v1.SourceService/SyncSource", r.source.SyncSource)

	connectUnary(routes, "/source.v1.SourceService/ClassifyDocument", r.source.ClassifyDocument)

	connectUnary(routes, "/source.v1.SourceService/DescribeConnector", r.source.DescribeConnector)

	connectUnary(routes, "/source.v1.SourceService/PreviewWithdrawal", r.source.PreviewWithdrawal)

	connectUnary(routes, wikiv1.WikiService_CreateReadingList_FullMethodName, r.wiki_page.CreateReadingList)
	connectUnary(routes, wikiv1.WikiService_GetReadingList_FullMethodName, r.wiki_page.GetReadingList)
	connectUnary(routes, wikiv1.WikiService_ListReadingLists_FullMethodName, r.wiki_page.ListReadingLists)
	connectUnary(routes, wikiv1.WikiService_UpdateReadingList_FullMethodName, r.wiki_page.UpdateReadingList)
	connectUnary(routes, wikiv1.WikiService_DeleteReadingList_FullMethodName, r.wiki_page.DeleteReadingList)
	connectUnary(routes, wikiv1.WikiService_ChangeReadingListPage_FullMethodName, r.wiki_page.ChangeReadingListPage)

	connectUnary(routes, "/wiki.v1.WikiService/CreateWikiPage", r.wiki_page.CreateWikiPage)

	connectUnary(routes, "/wiki.v1.WikiService/GetWikiPage", r.wiki_page.GetWikiPage)

	connectUnary(routes, "/wiki.v1.WikiService/ListWikiPages", r.wiki_page.ListWikiPages)

	connectUnary(routes, "/wiki.v1.WikiService/UpdateWikiPage", r.wiki_page.UpdateWikiPage)

	connectUnary(routes, "/wiki.v1.WikiService/DeleteWikiPage", r.wiki_page.DeleteWikiPage)

	connectUnary(routes, "/wiki.v1.WikiService/ReadPublishedPage", r.wiki_page.ReadPublishedPage)

	connectUnary(routes, "/wiki.v1.WikiService/BrowseDirectory", r.wiki_page.BrowseDirectory)

	connectUnary(routes, "/wiki.v1.WikiService/ListLibrary", r.wiki_page.ListLibrary)

	connectUnary(routes, "/wiki.v1.WikiService/SaveLibraryItem", r.wiki_page.SaveLibraryItem)

	connectUnary(routes, "/wiki.v1.WikiService/UploadDocument", r.wiki_page.UploadDocument)

	connectUnary(routes, "/wiki.v1.WikiService/WriteCase", r.wiki_page.WriteCase)

	connectUnary(routes, "/wiki.v1.WikiService/ListCaseReviews", r.wiki_page.ListCaseReviews)

	connectUnary(routes, "/wiki.v1.WikiService/ReviewCase", r.wiki_page.ReviewCase)

	connectUnary(routes, "/wiki.v1.WikiService/DocumentStatus", r.wiki_page.DocumentStatus)

	connectUnary(routes, "/wiki.v1.WikiService/SaveCompleteDocument", r.wiki_page.SaveCompleteDocument)

	connectUnary(routes, "/wiki.v1.WikiService/SyncDocument", r.wiki_page.SyncDocument)

	connectUnary(routes, "/wiki.v1.WikiService/SpaceGraph", r.wiki_page.SpaceGraph)

	connectUnary(routes, "/wiki.v1.WikiService/GetPageGraph", r.wiki_page.GetPageGraph)

	connectUnary(routes, "/wiki.v1.WikiService/ReviewEntry", r.wiki_page.ReviewEntry)

	connectUnary(routes, "/retrieval.v1.RetrievalService/SearchKnowledge", r.retrieval.SearchKnowledge)

	connectUnary(routes, "/retrieval.v1.RetrievalService/ReadRawSource", r.retrieval.ReadRawSource)

	connectUnary(routes, "/retrieval.v1.RetrievalService/GetRawFile", r.retrieval.GetRawFile)

	connectUnary(routes, "/retrieval.v1.RetrievalService/GetRawAsset", r.retrieval.GetRawAsset)

	connectUnary(routes, "/retrieval.v1.RetrievalService/ShareMedia", r.retrieval.ShareMedia)

}
