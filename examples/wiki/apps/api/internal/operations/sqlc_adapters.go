package operations

import (
	"context"
	"database/sql"
	"errors"
	contract_meta_schema "example.com/wiki/internal/domain/contracts/meta_schema"
	contract_source "example.com/wiki/internal/domain/contracts/source"
	contract_space "example.com/wiki/internal/domain/contracts/space"
	contract_wiki_page "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	"math"
)

func ProjectChanges(row queries.ChangesRow) (*contract_meta_schema.PageChange, error) {
	return &contract_meta_schema.PageChange{
		EntryId:   row.EntryID,
		Operation: row.Operation,
		PageKey:   row.PageKey,
		Reason:    row.Reason,
		RunId:     row.RunID,
	}, nil
}

func ProjectIssues(row queries.IssuesRow) (*contract_meta_schema.GovernanceIssue, error) {
	return &contract_meta_schema.GovernanceIssue{
		Detail:   row.Detail,
		Kind:     row.Kind,
		PageKey:  row.PageKey,
		SchemaId: row.SchemaID,
		SourceId: row.SourceID,
	}, nil
}

func ProjectConnectorItems(row queries.ConnectorItemsRow) (*contract_source.ConnectorItem, error) {
	return &contract_source.ConnectorItem{
		Container:  row.Container,
		ExternalId: row.ExternalID,
		Kind:       row.Kind,
		SourceId:   row.SourceID,
		State:      row.State,
		Version:    row.RemoteCursor,
	}, nil
}

func ProjectVisibleConnectorIssues(row queries.VisibleConnectorIssuesRow) (*contract_source.ConnectorProblem, error) {
	return &contract_source.ConnectorProblem{
		ExternalId: row.ExternalID,
		Updated:    row.UpdatedAt,
	}, nil
}

func ProjectVisibleConnectorItems(row queries.VisibleConnectorItemsRow) (*contract_source.ConnectorItem, error) {
	return &contract_source.ConnectorItem{
		Container:  row.Container,
		ExternalId: row.ExternalID,
		Kind:       row.Kind,
		SourceId:   row.SourceID,
		State:      row.State,
		Version:    row.RemoteCursor,
	}, nil
}

func ProjectAgentTokens(row queries.AgentTokensRow) (*contract_space.AgentToken, error) {
	return &contract_space.AgentToken{
		Expires:  row.Expires,
		FolderId: row.FolderID,
		Id:       row.ID,
		Label:    row.Label,
	}, nil
}

func ProjectInvitationsFor(row queries.InvitationsForRow) (*contract_space.SpaceInvitation, error) {
	return &contract_space.SpaceInvitation{
		Expires:   row.Expires,
		Id:        row.ID,
		InvitedBy: row.Name_2,
		Name:      row.Name,
		Role:      row.Role,
	}, nil
}

func ProjectListSpaceRoster(row queries.ListSpaceRosterRow) (*contract_space.Member, error) {
	return &contract_space.Member{
		Email:        row.Email,
		InvitationId: row.InvitationID,
		Name:         row.Name,
		Role:         row.Role,
	}, nil
}

func ProjectSpaceSummaries(row queries.SpaceSummariesRow) (*contract_space.SpaceSummary, error) {
	if row.Count < math.MinInt32 || row.Count > math.MaxInt32 {
		return nil, errors.New("SpaceSummaries.Count exceeds int32 range")
	}
	return &contract_space.SpaceSummary{
		Description: row.Description,
		Id:          row.ID,
		Members:     int32(row.Count),
		Name:        row.Name,
		Personal:    row.Personal,
		Role:        row.Role,
		Updated:     row.Latest,
	}, nil
}

func ProjectFrequentEntities(row queries.FrequentEntitiesRow) (*contract_wiki_page.FrequentEntity, error) {
	if row.N < math.MinInt32 || row.N > math.MaxInt32 {
		return nil, errors.New("FrequentEntities.N exceeds int32 range")
	}
	return &contract_wiki_page.FrequentEntity{
		PageKey:        row.PageKey,
		ReferringPages: int32(row.N),
		Title:          row.Title,
		TopicId:        row.TopicID,
	}, nil
}

func ProjectListPresence(row queries.ListPresenceRow) (*contract_wiki_page.Collaborator, error) {
	return &contract_wiki_page.Collaborator{
		Author: row.Author,
		Client: row.Client,
		Focus:  row.Focus,
	}, nil
}

type Digest string

func (s Digest) ConsumeEmailAction(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.ConsumeEmailAction(ctx, queries.ConsumeEmailActionParams{
		Digest:  string(s),
		Purpose: value,
	})
}

type byDigestAndExternalID struct {
	primary   string
	secondary string
}

func (id Digest) ExternalID(key string) byDigestAndExternalID {
	return byDigestAndExternalID{primary: string(id), secondary: key}
}

type byDigestAndID struct {
	primary   string
	secondary string
}

func (id Digest) ID(key string) byDigestAndID {
	return byDigestAndID{primary: string(id), secondary: key}
}

func (s byDigestAndID) GetAuthorizedAgent(ctx context.Context, db queries.Querier, value sql.NullString) (string, error) {
	return db.GetAuthorizedAgent(ctx, queries.GetAuthorizedAgentParams{
		Digest: s.primary,
		ID:     s.secondary,
		Scope:  value,
	})
}

type Email string

func (s Email) AcceptInvitation(ctx context.Context, db queries.Querier, value string) (queries.AcceptInvitationRow, error) {
	return db.AcceptInvitation(ctx, queries.AcceptInvitationParams{
		Email:  string(s),
		Digest: value,
	})
}

func (s Email) AcceptReceipt(ctx context.Context, db queries.Querier, value string) (sql.Result, error) {
	return db.AcceptReceipt(ctx, queries.AcceptReceiptParams{
		Email:  string(s),
		Digest: value,
	})
}

func (s Email) AcceptedInvite(ctx context.Context, db queries.Querier, value string) (queries.AcceptedInviteRow, error) {
	return db.AcceptedInvite(ctx, queries.AcceptedInviteParams{
		Email:  string(s),
		Digest: value,
	})
}

func (s Email) CreateSession(ctx context.Context, db queries.Querier, value string) error {
	return db.CreateSession(ctx, queries.CreateSessionParams{
		Email:  string(s),
		Digest: value,
	})
}

func (s Email) GetMemberRole(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.GetMemberRole(ctx, queries.GetMemberRoleParams{
		Email: string(s),
		ID:    value,
	})
}

func (s Email) InvitationDigest(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.InvitationDigest(ctx, queries.InvitationDigestParams{
		Email: string(s),
		ID:    value,
	})
}

func (s Email) ResetVerifier(ctx context.Context, db queries.Querier, value string) error {
	return db.ResetVerifier(ctx, queries.ResetVerifierParams{
		Email:    string(s),
		Verifier: value,
	})
}

type byEmailAndDigest struct {
	primary   string
	secondary string
}

func (id Email) Digest(key string) byEmailAndDigest {
	return byEmailAndDigest{primary: string(id), secondary: key}
}

func (s byEmailAndDigest) IssueEmailAction(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.IssueEmailAction(ctx, queries.IssueEmailActionParams{
		Email:   s.primary,
		Digest:  s.secondary,
		Purpose: value,
	})
}

type byEmailAndName struct {
	primary   string
	secondary string
}

func (id Email) Name(key string) byEmailAndName {
	return byEmailAndName{primary: string(id), secondary: key}
}

func (s byEmailAndName) RegisterAccount(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.RegisterAccount(ctx, queries.RegisterAccountParams{
		Email:    s.primary,
		Name:     s.secondary,
		Verifier: value,
	})
}

type ID string

func (s ID) SoftDeleteMetaSchema(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SoftDeleteMetaSchema(ctx, queries.SoftDeleteMetaSchemaParams{
		ID:        string(s),
		UpdatedAt: value,
	})
}

func (s ID) SoftDeleteSource(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SoftDeleteSource(ctx, queries.SoftDeleteSourceParams{
		ID:        string(s),
		UpdatedAt: value,
	})
}

func (s ID) SoftDeleteSpace(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SoftDeleteSpace(ctx, queries.SoftDeleteSpaceParams{
		ID:        string(s),
		UpdatedAt: value,
	})
}

func (s ID) SoftDeleteWikiPage(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SoftDeleteWikiPage(ctx, queries.SoftDeleteWikiPageParams{
		ID:        string(s),
		UpdatedAt: value,
	})
}

type byIDAndSlug struct {
	primary   string
	secondary string
}

func (id ID) Slug(key string) byIDAndSlug {
	return byIDAndSlug{primary: string(id), secondary: key}
}

type ItemID string

func (s ItemID) ListDocumentUpdates(ctx context.Context, db queries.Querier, value int64) ([]queries.ListDocumentUpdatesRow, error) {
	return db.ListDocumentUpdates(ctx, queries.ListDocumentUpdatesParams{
		ItemID: string(s),
		Seq:    value,
	})
}

func (s ItemID) SavedMutation(ctx context.Context, db queries.Querier, value string) (queries.SavedMutationRow, error) {
	return db.SavedMutation(ctx, queries.SavedMutationParams{
		ItemID:   string(s),
		Mutation: value,
	})
}

type byItemIDAndClient struct {
	primary   string
	secondary string
}

func (id ItemID) Client(key string) byItemIDAndClient {
	return byItemIDAndClient{primary: string(id), secondary: key}
}

type byItemIDAndID struct {
	primary   string
	secondary string
}

func (id ItemID) ID(key string) byItemIDAndID {
	return byItemIDAndID{primary: string(id), secondary: key}
}

func (s byItemIDAndID) LiveAccess(ctx context.Context, db queries.Querier, value string) (queries.LiveAccessRow, error) {
	return db.LiveAccess(ctx, queries.LiveAccessParams{
		ItemID: s.primary,
		ID:     s.secondary,
		Digest: value,
	})
}

type byItemIDAndMutation struct {
	primary   string
	secondary string
}

func (id ItemID) Mutation(key string) byItemIDAndMutation {
	return byItemIDAndMutation{primary: string(id), secondary: key}
}

func (s byItemIDAndMutation) AppendMutationIfAbsent(ctx context.Context, db queries.Querier, value []byte) error {
	return db.AppendMutationIfAbsent(ctx, queries.AppendMutationIfAbsentParams{
		ItemID:   s.primary,
		Mutation: s.secondary,
		Payload:  value,
	})
}

func (s byItemIDAndMutation) InsertInitialMutation(ctx context.Context, db queries.Querier, value []byte) error {
	return db.InsertInitialMutation(ctx, queries.InsertInitialMutationParams{
		ItemID:   s.primary,
		Mutation: s.secondary,
		Payload:  value,
	})
}

type PageID string

func (s PageID) RefreshPointers(ctx context.Context, db queries.Querier, value int64) error {
	return db.RefreshPointers(ctx, queries.RefreshPointersParams{
		PageID:      string(s),
		PageVersion: value,
	})
}

func (s PageID) RefreshRoutes(ctx context.Context, db queries.Querier, value int64) error {
	return db.RefreshRoutes(ctx, queries.RefreshRoutesParams{
		PageID:      string(s),
		PageVersion: value,
	})
}

type ParentID string

func (s ParentID) ResolveParentIssue(ctx context.Context, db queries.Querier, value string) error {
	return db.ResolveParentIssue(ctx, queries.ResolveParentIssueParams{
		ParentID:   string(s),
		ExternalID: value,
	})
}

type byParentIDAndExternalID struct {
	primary   string
	secondary string
}

func (id ParentID) ExternalID(key string) byParentIDAndExternalID {
	return byParentIDAndExternalID{primary: string(id), secondary: key}
}

func (s byParentIDAndExternalID) ParentIssue(ctx context.Context, db queries.Querier, value string) error {
	return db.ParentIssue(ctx, queries.ParentIssueParams{
		ParentID:   s.primary,
		ExternalID: s.secondary,
		Detail:     value,
	})
}

type SchemaID string

type bySchemaIDAndID struct {
	primary   string
	secondary string
}

func (id SchemaID) ID(key string) bySchemaIDAndID {
	return bySchemaIDAndID{primary: string(id), secondary: key}
}

type SourceID string

func (s SourceID) ClearOldRoute(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearOldRoute(ctx, queries.ClearOldRouteParams{
		SourceID: string(s),
		RouteKey: value,
	})
}

func (s SourceID) RawObservation(ctx context.Context, db queries.Querier, value string) (queries.RawObservationRow, error) {
	return db.RawObservation(ctx, queries.RawObservationParams{
		SourceID: string(s),
		Cursor:   value,
	})
}

func (s SourceID) RecordRefreshFailure(ctx context.Context, db queries.Querier, value string) error {
	return db.RecordRefreshFailure(ctx, queries.RecordRefreshFailureParams{
		SourceID: string(s),
		RunID:    value,
	})
}

type bySourceIDAndCursor struct {
	primary   string
	secondary string
}

func (id SourceID) Cursor(key string) bySourceIDAndCursor {
	return bySourceIDAndCursor{primary: string(id), secondary: key}
}

func (s bySourceIDAndCursor) RecordedStatements(ctx context.Context, db queries.Querier, value string) (queries.RecordedStatementsRow, error) {
	return db.RecordedStatements(ctx, queries.RecordedStatementsParams{
		SourceID: s.primary,
		Cursor:   s.secondary,
		Parser:   value,
	})
}

type bySourceIDAndExternalID struct {
	primary   string
	secondary string
}

func (id SourceID) ExternalID(key string) bySourceIDAndExternalID {
	return bySourceIDAndExternalID{primary: string(id), secondary: key}
}

func (s bySourceIDAndExternalID) RemoteIdentity(ctx context.Context, db queries.Querier, value string) (queries.RemoteIdentityRow, error) {
	return db.RemoteIdentity(ctx, queries.RemoteIdentityParams{
		SourceID:   s.primary,
		ExternalID: s.secondary,
		Revision:   value,
	})
}

type bySourceIDAndOrigin struct {
	primary   string
	secondary string
}

func (id SourceID) Origin(key string) bySourceIDAndOrigin {
	return bySourceIDAndOrigin{primary: string(id), secondary: key}
}

type bySourceIDAndSchemaID struct {
	primary   string
	secondary string
}

func (id SourceID) SchemaID(key string) bySourceIDAndSchemaID {
	return bySourceIDAndSchemaID{primary: string(id), secondary: key}
}

type SpaceID string

func (s SpaceID) AccessSuspended(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.AccessSuspended(ctx, queries.AccessSuspendedParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

func (s SpaceID) ActiveDocument(ctx context.Context, db queries.Querier, value string) (queries.ActiveDocumentRow, error) {
	return db.ActiveDocument(ctx, queries.ActiveDocumentParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) AddSpaceOwner(ctx context.Context, db queries.Querier, value string) error {
	return db.AddSpaceOwner(ctx, queries.AddSpaceOwnerParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) BeginPublication(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.BeginPublication(ctx, queries.BeginPublicationParams{
		SpaceID:   string(s),
		ActiveRun: value,
	})
}

func (s SpaceID) CanEditDocument(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.CanEditDocument(ctx, queries.CanEditDocumentParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) CandidateCopies(ctx context.Context, db queries.Querier, value string) ([]string, error) {
	return db.CandidateCopies(ctx, queries.CandidateCopiesParams{
		SpaceID:   string(s),
		SourceIds: value,
	})
}

func (s SpaceID) ClearEvidence(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearEvidence(ctx, queries.ClearEvidenceParams{
		SpaceID: string(s),
		PageKey: value,
	})
}

func (s SpaceID) ClearLinks(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearLinks(ctx, queries.ClearLinksParams{
		SpaceID: string(s),
		FromKey: value,
	})
}

func (s SpaceID) ClearRawSearch(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearRawSearch(ctx, queries.ClearRawSearchParams{
		SpaceID: string(s),
		Subject: value,
	})
}

func (s SpaceID) ClearShares(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearShares(ctx, queries.ClearSharesParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

func (s SpaceID) ClearWikiSearch(ctx context.Context, db queries.Querier, value string) error {
	return db.ClearWikiSearch(ctx, queries.ClearWikiSearchParams{
		SpaceID: string(s),
		Subject: value,
	})
}

func (s SpaceID) DeleteIssues(ctx context.Context, db queries.Querier, value string) error {
	return db.DeleteIssues(ctx, queries.DeleteIssuesParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

func (s SpaceID) DeleteLibraryItem(ctx context.Context, db queries.Querier, value string) error {
	return db.DeleteLibraryItem(ctx, queries.DeleteLibraryItemParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) DemoteOwner(ctx context.Context, db queries.Querier, value string) (sql.Result, error) {
	return db.DemoteOwner(ctx, queries.DemoteOwnerParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) DirectoryCount(ctx context.Context, db queries.Querier, value int64) (int64, error) {
	return db.DirectoryCount(ctx, queries.DirectoryCountParams{
		SpaceID:  string(s),
		Archived: value,
	})
}

func (s SpaceID) DirectoryPageKeys(ctx context.Context, db queries.Querier, value string) ([]queries.DirectoryPageKeysRow, error) {
	return db.DirectoryPageKeys(ctx, queries.DirectoryPageKeysParams{
		SpaceID:  string(s),
		PageKeys: value,
	})
}

func (s SpaceID) DocumentRevision(ctx context.Context, db queries.Querier, value string) (queries.DocumentRevisionRow, error) {
	return db.DocumentRevision(ctx, queries.DocumentRevisionParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) EmbeddingDimension(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.EmbeddingDimension(ctx, queries.EmbeddingDimensionParams{
		SpaceID: string(s),
		Model:   value,
	})
}

func (s SpaceID) EndPublication(ctx context.Context, db queries.Querier, value string) error {
	return db.EndPublication(ctx, queries.EndPublicationParams{
		SpaceID:   string(s),
		ActiveRun: value,
	})
}

func (s SpaceID) ExpireInvitations(ctx context.Context, db queries.Querier, value string) error {
	return db.ExpireInvitations(ctx, queries.ExpireInvitationsParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) FinishInput(ctx context.Context, db queries.Querier, value string) error {
	return db.FinishInput(ctx, queries.FinishInputParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

func (s SpaceID) ForgetInboundEdits(ctx context.Context, db queries.Querier, value string) error {
	return db.ForgetInboundEdits(ctx, queries.ForgetInboundEditsParams{
		SpaceID:      string(s),
		SourceSchema: value,
	})
}

func (s SpaceID) FrequentEntities(ctx context.Context, db queries.Querier, value string) ([]queries.FrequentEntitiesRow, error) {
	return db.FrequentEntities(ctx, queries.FrequentEntitiesParams{
		SpaceID:         string(s),
		EligibleSchemas: value,
	})
}

func (s SpaceID) GovernanceStale(ctx context.Context, db queries.Querier, value string) ([]queries.GovernanceStaleRow, error) {
	return db.GovernanceStale(ctx, queries.GovernanceStaleParams{
		SpaceID: string(s),
		Cutoff:  value,
	})
}

func (s SpaceID) GraphCenter(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.GraphCenter(ctx, queries.GraphCenterParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) GraphIncident(ctx context.Context, db queries.Querier, value string) ([]queries.GraphIncidentRow, error) {
	return db.GraphIncident(ctx, queries.GraphIncidentParams{
		SpaceID:  string(s),
		Frontier: value,
	})
}

func (s SpaceID) GroupStats(ctx context.Context, db queries.Querier, value int64) ([]queries.GroupStatsRow, error) {
	return db.GroupStats(ctx, queries.GroupStatsParams{
		SpaceID:  string(s),
		Archived: value,
	})
}

func (s SpaceID) InputObligations(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.InputObligations(ctx, queries.InputObligationsParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

func (s SpaceID) LiftWiki(ctx context.Context, db queries.Querier, value string) ([]queries.LiftWikiRow, error) {
	return db.LiftWiki(ctx, queries.LiftWikiParams{
		SpaceID:  string(s),
		ChunkIds: value,
	})
}

func (s SpaceID) LinksForHit(ctx context.Context, db queries.Querier, value string) ([]string, error) {
	return db.LinksForHit(ctx, queries.LinksForHitParams{
		SpaceID: string(s),
		FromKey: value,
	})
}

func (s SpaceID) ListLibraryItems(ctx context.Context, db queries.Querier, value string) ([]queries.ListLibraryItemsRow, error) {
	return db.ListLibraryItems(ctx, queries.ListLibraryItemsParams{
		SpaceID:          string(s),
		CreatorPrincipal: value,
	})
}

func (s SpaceID) ListRefreshRuns(ctx context.Context, db queries.Querier, value int64) ([]queries.RefreshRun, error) {
	return db.ListRefreshRuns(ctx, queries.ListRefreshRunsParams{
		SpaceID: string(s),
		Limit:   value,
	})
}

func (s SpaceID) ListSpaceRoster(ctx context.Context, db queries.Querier, value bool) ([]queries.ListSpaceRosterRow, error) {
	return db.ListSpaceRoster(ctx, queries.ListSpaceRosterParams{
		SpaceID:            string(s),
		IncludeInvitations: value,
	})
}

func (s SpaceID) LiveSourceCount(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.LiveSourceCount(ctx, queries.LiveSourceCountParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) MatchEmbeddings(ctx context.Context, db queries.Querier, value string) ([]queries.MatchEmbeddingsRow, error) {
	return db.MatchEmbeddings(ctx, queries.MatchEmbeddingsParams{
		SpaceID: string(s),
		Model:   value,
	})
}

func (s SpaceID) MatchMediaEmbeddings(ctx context.Context, db queries.Querier, value string) ([]queries.MatchMediaEmbeddingsRow, error) {
	return db.MatchMediaEmbeddings(ctx, queries.MatchMediaEmbeddingsParams{
		SpaceID: string(s),
		Model:   value,
	})
}

func (s SpaceID) MatchTerms(ctx context.Context, db queries.Querier, value string) ([]queries.MatchTermsRow, error) {
	return db.MatchTerms(ctx, queries.MatchTermsParams{
		SpaceID:   string(s),
		SearchLex: value,
	})
}

func (s SpaceID) MissingStatements(ctx context.Context, db queries.Querier, value string) ([]queries.MissingStatementsRow, error) {
	return db.MissingStatements(ctx, queries.MissingStatementsParams{
		SpaceID: string(s),
		Parser:  value,
	})
}

func (s SpaceID) ObjectBytes(ctx context.Context, db queries.Querier, value string) ([]byte, error) {
	return db.ObjectBytes(ctx, queries.ObjectBytesParams{
		SpaceID: string(s),
		Digest:  value,
	})
}

func (s SpaceID) Observations(ctx context.Context, db queries.Querier, value string) ([]queries.ObservationsRow, error) {
	return db.Observations(ctx, queries.ObservationsParams{
		SpaceID: string(s),
		Parser:  value,
	})
}

func (s SpaceID) PendingCase(ctx context.Context, db queries.Querier, value string) (queries.PendingCaseRow, error) {
	return db.PendingCase(ctx, queries.PendingCaseParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) PendingInboundEdits(ctx context.Context, db queries.Querier, value string) ([]queries.PendingInboundEditsRow, error) {
	return db.PendingInboundEdits(ctx, queries.PendingInboundEditsParams{
		SpaceID:      string(s),
		SourceSchema: value,
	})
}

func (s SpaceID) PersonalOwner(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.PersonalOwner(ctx, queries.PersonalOwnerParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) PersonalSpace(ctx context.Context, db queries.Querier, value string) error {
	return db.PersonalSpace(ctx, queries.PersonalSpaceParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) PromoteQueuedRun(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.PromoteQueuedRun(ctx, queries.PromoteQueuedRunParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) PublishFacts(ctx context.Context, db queries.Querier, value string) error {
	return db.PublishFacts(ctx, queries.PublishFactsParams{
		SpaceID: string(s),
		Payload: value,
	})
}

func (s SpaceID) ReadEvidence(ctx context.Context, db queries.Querier, value string) ([]queries.ReadEvidenceRow, error) {
	return db.ReadEvidence(ctx, queries.ReadEvidenceParams{
		SpaceID:  string(s),
		Evidence: value,
	})
}

func (s SpaceID) RegisteredCase(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.RegisteredCase(ctx, queries.RegisteredCaseParams{
		SpaceID: string(s),
		ItemID:  value,
	})
}

func (s SpaceID) RemoveIssuePage(ctx context.Context, db queries.Querier, value string) error {
	return db.RemoveIssuePage(ctx, queries.RemoveIssuePageParams{
		SpaceID: string(s),
		PageKey: value,
	})
}

func (s SpaceID) RemoveMember(ctx context.Context, db queries.Querier, value string) (sql.Result, error) {
	return db.RemoveMember(ctx, queries.RemoveMemberParams{
		SpaceID: string(s),
		Email:   value,
	})
}

func (s SpaceID) RemoveReviews(ctx context.Context, db queries.Querier, value string) error {
	return db.RemoveReviews(ctx, queries.RemoveReviewsParams{
		SpaceID: string(s),
		PageKey: value,
	})
}

func (s SpaceID) ResolveKey(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.ResolveKey(ctx, queries.ResolveKeyParams{
		SpaceID: string(s),
		PageKey: value,
	})
}

func (s SpaceID) RetireTopic(ctx context.Context, db queries.Querier, value string) error {
	return db.RetireTopic(ctx, queries.RetireTopicParams{
		SpaceID: string(s),
		TopicID: value,
	})
}

func (s SpaceID) RetryAbandonedRun(ctx context.Context, db queries.Querier, value string) error {
	return db.RetryAbandonedRun(ctx, queries.RetryAbandonedRunParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) RevokeAgent(ctx context.Context, db queries.Querier, value string) error {
	return db.RevokeAgent(ctx, queries.RevokeAgentParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) SearchRows(ctx context.Context, db queries.Querier, value string) ([]queries.SearchRowsRow, error) {
	return db.SearchRows(ctx, queries.SearchRowsParams{
		SpaceID:  string(s),
		ChunkIds: value,
	})
}

func (s SpaceID) SearchSources(ctx context.Context, db queries.Querier, value string) ([]string, error) {
	return db.SearchSources(ctx, queries.SearchSourcesParams{
		SpaceID:  string(s),
		ParentID: value,
	})
}

func (s SpaceID) SearchSubjects(ctx context.Context, db queries.Querier, value string) ([]queries.SearchSubjectsRow, error) {
	return db.SearchSubjects(ctx, queries.SearchSubjectsParams{
		SpaceID:  string(s),
		PageKeys: value,
	})
}

func (s SpaceID) SessionGrant(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.SessionGrant(ctx, queries.SessionGrantParams{
		SpaceID: string(s),
		Digest:  value,
	})
}

func (s SpaceID) UndoRetire(ctx context.Context, db queries.Querier, value string) error {
	return db.UndoRetire(ctx, queries.UndoRetireParams{
		SpaceID:  string(s),
		SchemaID: value,
	})
}

func (s SpaceID) ValidFolder(ctx context.Context, db queries.Querier, value string) (bool, error) {
	return db.ValidFolder(ctx, queries.ValidFolderParams{
		SpaceID: string(s),
		ID:      value,
	})
}

func (s SpaceID) WithdrawObligations(ctx context.Context, db queries.Querier, value string) error {
	return db.WithdrawObligations(ctx, queries.WithdrawObligationsParams{
		SpaceID:  string(s),
		SourceID: value,
	})
}

type bySpaceIDAndActiveRun struct {
	primary   string
	secondary string
}

func (id SpaceID) ActiveRun(key string) bySpaceIDAndActiveRun {
	return bySpaceIDAndActiveRun{primary: string(id), secondary: key}
}

type bySpaceIDAndActor struct {
	primary   string
	secondary string
}

func (id SpaceID) Actor(key string) bySpaceIDAndActor {
	return bySpaceIDAndActor{primary: string(id), secondary: key}
}

type bySpaceIDAndBeforeID struct {
	primary   string
	secondary string
}

func (id SpaceID) BeforeID(key string) bySpaceIDAndBeforeID {
	return bySpaceIDAndBeforeID{primary: string(id), secondary: key}
}

type bySpaceIDAndChannel struct {
	primary   string
	secondary string
}

func (id SpaceID) Channel(key string) bySpaceIDAndChannel {
	return bySpaceIDAndChannel{primary: string(id), secondary: key}
}

type bySpaceIDAndDigest struct {
	primary   string
	secondary string
}

func (id SpaceID) Digest(key string) bySpaceIDAndDigest {
	return bySpaceIDAndDigest{primary: string(id), secondary: key}
}

func (s bySpaceIDAndDigest) StoreObject(ctx context.Context, db queries.Querier, value []byte) error {
	return db.StoreObject(ctx, queries.StoreObjectParams{
		SpaceID: s.primary,
		Digest:  s.secondary,
		Content: value,
	})
}

func (s bySpaceIDAndDigest) VerifyAgent(ctx context.Context, db queries.Querier, value sql.NullString) (bool, error) {
	return db.VerifyAgent(ctx, queries.VerifyAgentParams{
		SpaceID: s.primary,
		Digest:  s.secondary,
		Scope:   value,
	})
}

type bySpaceIDAndEmail struct {
	primary   string
	secondary string
}

func (id SpaceID) Email(key string) bySpaceIDAndEmail {
	return bySpaceIDAndEmail{primary: string(id), secondary: key}
}

func (s bySpaceIDAndEmail) AddInvitedMember(ctx context.Context, db queries.Querier, value string) (sql.Result, error) {
	return db.AddInvitedMember(ctx, queries.AddInvitedMemberParams{
		SpaceID: s.primary,
		Email:   s.secondary,
		Role:    value,
	})
}

func (s bySpaceIDAndEmail) SetMemberRole(ctx context.Context, db queries.Querier, value string) (sql.Result, error) {
	return db.SetMemberRole(ctx, queries.SetMemberRoleParams{
		SpaceID: s.primary,
		Email:   s.secondary,
		Role:    value,
	})
}

type bySpaceIDAndFromKey struct {
	primary   string
	secondary string
}

func (id SpaceID) FromKey(key string) bySpaceIDAndFromKey {
	return bySpaceIDAndFromKey{primary: string(id), secondary: key}
}

type bySpaceIDAndID struct {
	primary   string
	secondary string
}

func (id SpaceID) ID(key string) bySpaceIDAndID {
	return bySpaceIDAndID{primary: string(id), secondary: key}
}

func (s bySpaceIDAndID) AuditJoint(ctx context.Context, db queries.Querier, value string) (queries.AuditJointRow, error) {
	return db.AuditJoint(ctx, queries.AuditJointParams{
		SpaceID: s.primary,
		ID:      s.secondary,
		Cursor:  value,
	})
}

func (s bySpaceIDAndID) CompleteBody(ctx context.Context, db queries.Querier, value string) error {
	return db.CompleteBody(ctx, queries.CompleteBodyParams{
		SpaceID:       s.primary,
		ID:            s.secondary,
		CompletedBody: value,
	})
}

func (s bySpaceIDAndID) DirectoryBoundary(ctx context.Context, db queries.Querier, value int64) (string, error) {
	return db.DirectoryBoundary(ctx, queries.DirectoryBoundaryParams{
		SpaceID:  s.primary,
		ID:       s.secondary,
		Archived: value,
	})
}

func (s bySpaceIDAndID) PendingCases(ctx context.Context, db queries.Querier, value int64) ([]string, error) {
	return db.PendingCases(ctx, queries.PendingCasesParams{
		SpaceID: s.primary,
		ID:      s.secondary,
		Limit:   value,
	})
}

func (s bySpaceIDAndID) PreviousFileHash(ctx context.Context, db queries.Querier, value string) (string, error) {
	return db.PreviousFileHash(ctx, queries.PreviousFileHashParams{
		SpaceID:    s.primary,
		ID:         s.secondary,
		SyncCursor: value,
	})
}

func (s bySpaceIDAndID) RestoreType(ctx context.Context, db queries.Querier, value int64) (sql.Result, error) {
	return db.RestoreType(ctx, queries.RestoreTypeParams{
		SpaceID: s.primary,
		ID:      s.secondary,
		Version: value,
	})
}

func (s bySpaceIDAndID) Revision(ctx context.Context, db queries.Querier, value string) (queries.RevisionRow, error) {
	return db.Revision(ctx, queries.RevisionParams{
		SpaceID:  s.primary,
		ID:       s.secondary,
		Revision: value,
	})
}

func (s bySpaceIDAndID) SetRunPhase(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SetRunPhase(ctx, queries.SetRunPhaseParams{
		SpaceID: s.primary,
		ID:      s.secondary,
		Phase:   value,
	})
}

func (s bySpaceIDAndID) SetSourceProgress(ctx context.Context, db queries.Querier, value string) (int64, error) {
	return db.SetSourceProgress(ctx, queries.SetSourceProgressParams{
		SpaceID:       s.primary,
		ID:            s.secondary,
		SourceResults: value,
	})
}

type bySpaceIDAndModel struct {
	primary   string
	secondary string
}

func (id SpaceID) Model(key string) bySpaceIDAndModel {
	return bySpaceIDAndModel{primary: string(id), secondary: key}
}

func (s bySpaceIDAndModel) PendingEmbeddings(ctx context.Context, db queries.Querier, value int64) ([]queries.PendingEmbeddingsRow, error) {
	return db.PendingEmbeddings(ctx, queries.PendingEmbeddingsParams{
		SpaceID: s.primary,
		Model:   s.secondary,
		Limit:   value,
	})
}

type bySpaceIDAndOldKey struct {
	primary   string
	secondary string
}

func (id SpaceID) OldKey(key string) bySpaceIDAndOldKey {
	return bySpaceIDAndOldKey{primary: string(id), secondary: key}
}

func (s bySpaceIDAndOldKey) Redirect(ctx context.Context, db queries.Querier, value string) error {
	return db.Redirect(ctx, queries.RedirectParams{
		SpaceID: s.primary,
		OldKey:  s.secondary,
		NewKey:  value,
	})
}

type bySpaceIDAndOrigin struct {
	primary   string
	secondary string
}

func (id SpaceID) Origin(key string) bySpaceIDAndOrigin {
	return bySpaceIDAndOrigin{primary: string(id), secondary: key}
}

func (s bySpaceIDAndOrigin) CaseDocument(ctx context.Context, db queries.Querier, value string) (queries.CaseDocumentRow, error) {
	return db.CaseDocument(ctx, queries.CaseDocumentParams{
		SpaceID: s.primary,
		Origin:  s.secondary,
		CaseID:  value,
	})
}

type bySpaceIDAndPageIds struct {
	primary   string
	secondary string
}

func (id SpaceID) PageIds(key string) bySpaceIDAndPageIds {
	return bySpaceIDAndPageIds{primary: string(id), secondary: key}
}

func (s bySpaceIDAndPageIds) DirectorySelection(ctx context.Context, db queries.Querier, value int64) ([]queries.DirectorySelectionRow, error) {
	return db.DirectorySelection(ctx, queries.DirectorySelectionParams{
		SpaceID:  s.primary,
		PageIds:  s.secondary,
		Archived: value,
	})
}

type bySpaceIDAndPageKey struct {
	primary   string
	secondary string
}

func (id SpaceID) PageKey(key string) bySpaceIDAndPageKey {
	return bySpaceIDAndPageKey{primary: string(id), secondary: key}
}

func (s bySpaceIDAndPageKey) InvalidReview(ctx context.Context, db queries.Querier, value string) error {
	return db.InvalidReview(ctx, queries.InvalidReviewParams{
		SpaceID: s.primary,
		PageKey: s.secondary,
		EntryID: value,
	})
}

func (s bySpaceIDAndPageKey) MarkRetiredEntry(ctx context.Context, db queries.Querier, value string) error {
	return db.MarkRetiredEntry(ctx, queries.MarkRetiredEntryParams{
		SpaceID: s.primary,
		PageKey: s.secondary,
		EntryID: value,
	})
}

type bySpaceIDAndPageKeys struct {
	primary   string
	secondary string
}

func (id SpaceID) PageKeys(key string) bySpaceIDAndPageKeys {
	return bySpaceIDAndPageKeys{primary: string(id), secondary: key}
}

type bySpaceIDAndSchemaID struct {
	primary   string
	secondary string
}

func (id SpaceID) SchemaID(key string) bySpaceIDAndSchemaID {
	return bySpaceIDAndSchemaID{primary: string(id), secondary: key}
}

func (s bySpaceIDAndSchemaID) ArchiveDefinition(ctx context.Context, db queries.Querier, value string) error {
	return db.ArchiveDefinition(ctx, queries.ArchiveDefinitionParams{
		SpaceID:    s.primary,
		SchemaID:   s.secondary,
		Definition: value,
	})
}

func (s bySpaceIDAndSchemaID) DirectoryCountType(ctx context.Context, db queries.Querier, value int64) (int64, error) {
	return db.DirectoryCountType(ctx, queries.DirectoryCountTypeParams{
		SpaceID:  s.primary,
		SchemaID: s.secondary,
		Archived: value,
	})
}

func (s bySpaceIDAndSchemaID) GroupRecent(ctx context.Context, db queries.Querier, value int64) ([]queries.GroupRecentRow, error) {
	return db.GroupRecent(ctx, queries.GroupRecentParams{
		SpaceID:  s.primary,
		SchemaID: s.secondary,
		Archived: value,
	})
}

func (s bySpaceIDAndSchemaID) PublishFrozen(ctx context.Context, db queries.Querier, value string) error {
	return db.PublishFrozen(ctx, queries.PublishFrozenParams{
		SpaceID:    s.primary,
		SchemaID:   s.secondary,
		Definition: value,
	})
}

type bySpaceIDAndSearchLex struct {
	primary   string
	secondary string
}

func (id SpaceID) SearchLex(key string) bySpaceIDAndSearchLex {
	return bySpaceIDAndSearchLex{primary: string(id), secondary: key}
}

func (s bySpaceIDAndSearchLex) MatchIdentifier(ctx context.Context, db queries.Querier, value string) ([]queries.MatchIdentifierRow, error) {
	return db.MatchIdentifier(ctx, queries.MatchIdentifierParams{
		SpaceID:   s.primary,
		SearchLex: s.secondary,
		Code:      value,
	})
}

type bySpaceIDAndSourceID struct {
	primary   string
	secondary string
}

func (id SpaceID) SourceID(key string) bySpaceIDAndSourceID {
	return bySpaceIDAndSourceID{primary: string(id), secondary: key}
}

func (s bySpaceIDAndSourceID) FileDetails(ctx context.Context, db queries.Querier, value string) (queries.FileDetailsRow, error) {
	return db.FileDetails(ctx, queries.FileDetailsParams{
		SpaceID:  s.primary,
		SourceID: s.secondary,
		Cursor:   value,
	})
}

func (s bySpaceIDAndSourceID) MarkOutdated(ctx context.Context, db queries.Querier, value string) error {
	return db.MarkOutdated(ctx, queries.MarkOutdatedParams{
		SpaceID:         s.primary,
		SourceID:        s.secondary,
		CurrentRevision: value,
	})
}

func (s bySpaceIDAndSourceID) SourceBacklinks(ctx context.Context, db queries.Querier, value string) ([]string, error) {
	return db.SourceBacklinks(ctx, queries.SourceBacklinksParams{
		SpaceID:  s.primary,
		SourceID: s.secondary,
		Cursor:   value,
	})
}

type bySpaceIDAndSourceSchema struct {
	primary   string
	secondary string
}

func (id SpaceID) SourceSchema(key string) bySpaceIDAndSourceSchema {
	return bySpaceIDAndSourceSchema{primary: string(id), secondary: key}
}

type TokenID string

func (s TokenID) GrantCase(ctx context.Context, db queries.Querier, value string) error {
	return db.GrantCase(ctx, queries.GrantCaseParams{
		TokenID:  string(s),
		FolderID: value,
	})
}

type namedScope0 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) ErrorSummary(value string) namedScope0 {
	return namedScope0{parent: s, value: value}
}

type namedScope1 struct {
	parent namedScope0
	value  string
}

func (s namedScope0) FinishedAt(value string) namedScope1 {
	return namedScope1{parent: s, value: value}
}

type namedScope2 struct {
	parent bySpaceIDAndOrigin
	value  string
}

func (s bySpaceIDAndOrigin) CaseID(value string) namedScope2 {
	return namedScope2{parent: s, value: value}
}

type namedScope3 struct {
	parent namedScope2
	value  string
}

func (s namedScope2) Cursor(value string) namedScope3 {
	return namedScope3{parent: s, value: value}
}

type namedScope4 struct {
	parent namedScope3
	value  string
}

func (s namedScope3) EventID(value string) namedScope4 {
	return namedScope4{parent: s, value: value}
}

type namedScope5 struct {
	parent namedScope4
	value  string
}

func (s namedScope4) PayloadDigest(value string) namedScope5 {
	return namedScope5{parent: s, value: value}
}

type namedScope6 struct {
	parent namedScope5
	value  string
}

func (s namedScope5) TokenID(value string) namedScope6 {
	return namedScope6{parent: s, value: value}
}

type namedScope7 struct {
	parent bySpaceIDAndPageKey
	value  string
}

func (s bySpaceIDAndPageKey) EntryID(value string) namedScope7 {
	return namedScope7{parent: s, value: value}
}

type namedScope8 struct {
	parent namedScope7
	value  string
}

func (s namedScope7) Operation(value string) namedScope8 {
	return namedScope8{parent: s, value: value}
}

type namedScope9 struct {
	parent namedScope8
	value  string
}

func (s namedScope8) Reason(value string) namedScope9 {
	return namedScope9{parent: s, value: value}
}

type namedScope10 struct {
	parent namedScope9
	value  string
}

func (s namedScope9) RunID(value string) namedScope10 {
	return namedScope10{parent: s, value: value}
}

type namedScope11 struct {
	parent bySpaceIDAndPageKey
	value  string
}

func (s bySpaceIDAndPageKey) Detail(value string) namedScope11 {
	return namedScope11{parent: s, value: value}
}

type namedScope12 struct {
	parent namedScope11
	value  string
}

func (s namedScope11) Evidence(value string) namedScope12 {
	return namedScope12{parent: s, value: value}
}

type namedScope13 struct {
	parent namedScope12
	value  string
}

func (s namedScope12) Kind(value string) namedScope13 {
	return namedScope13{parent: s, value: value}
}

type namedScope14 struct {
	parent namedScope13
	value  string
}

func (s namedScope13) SchemaID(value string) namedScope14 {
	return namedScope14{parent: s, value: value}
}

type namedScope15 struct {
	parent namedScope14
	value  string
}

func (s namedScope14) SourceID(value string) namedScope15 {
	return namedScope15{parent: s, value: value}
}

type namedScope16 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) ActorRole(value string) namedScope16 {
	return namedScope16{parent: s, value: value}
}

type namedScope17 struct {
	parent namedScope16
	value  string
}

func (s namedScope16) InvitedBy(value string) namedScope17 {
	return namedScope17{parent: s, value: value}
}

type namedScope18 struct {
	parent bySpaceIDAndDigest
	value  string
}

func (s bySpaceIDAndDigest) FolderID(value string) namedScope18 {
	return namedScope18{parent: s, value: value}
}

type namedScope19 struct {
	parent namedScope18
	value  sql.NullString
}

func (s namedScope18) Scope(value sql.NullString) namedScope19 {
	return namedScope19{parent: s, value: value}
}

type namedScope20 struct {
	parent namedScope2
	value  string
}

func (s namedScope2) EventID(value string) namedScope20 {
	return namedScope20{parent: s, value: value}
}

type namedScope21 struct {
	parent bySpaceIDAndID
	value  int64
}

func (s bySpaceIDAndID) ChangedCount(value int64) namedScope21 {
	return namedScope21{parent: s, value: value}
}

type namedScope22 struct {
	parent namedScope21
	value  int64
}

func (s namedScope21) PublicationCount(value int64) namedScope22 {
	return namedScope22{parent: s, value: value}
}

type namedScope23 struct {
	parent namedScope22
	value  int64
}

func (s namedScope22) WithdrawnCount(value int64) namedScope23 {
	return namedScope23{parent: s, value: value}
}

type namedScope24 struct {
	parent bySpaceIDAndSourceID
	value  string
}

func (s bySpaceIDAndSourceID) Attempt(value string) namedScope24 {
	return namedScope24{parent: s, value: value}
}

type namedScope25 struct {
	parent namedScope24
	value  string
}

func (s namedScope24) DocumentID(value string) namedScope25 {
	return namedScope25{parent: s, value: value}
}

type namedScope26 struct {
	parent namedScope25
	value  string
}

func (s namedScope25) Revision(value string) namedScope26 {
	return namedScope26{parent: s, value: value}
}

type namedScope27 struct {
	parent namedScope26
	value  string
}

func (s namedScope26) TopicID(value string) namedScope27 {
	return namedScope27{parent: s, value: value}
}

type namedScope28 struct {
	parent bySpaceIDAndActiveRun
	value  int64
}

func (s bySpaceIDAndActiveRun) Generation(value int64) namedScope28 {
	return namedScope28{parent: s, value: value}
}

type namedScope29 struct {
	parent namedScope28
	value  int64
}

func (s namedScope28) InputGeneration(value int64) namedScope29 {
	return namedScope29{parent: s, value: value}
}

type namedScope30 struct {
	parent namedScope29
	value  int64
}

func (s namedScope29) PermissionEpoch(value int64) namedScope30 {
	return namedScope30{parent: s, value: value}
}

type namedScope31 struct {
	parent bySpaceIDAndSourceID
	value  string
}

func (s bySpaceIDAndSourceID) Cursor(value string) namedScope31 {
	return namedScope31{parent: s, value: value}
}

type namedScope32 struct {
	parent namedScope31
	value  string
}

func (s namedScope31) PreviousCursor(value string) namedScope32 {
	return namedScope32{parent: s, value: value}
}

type namedScope33 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Digest(value string) namedScope33 {
	return namedScope33{parent: s, value: value}
}

type namedScope34 struct {
	parent namedScope33
	value  string
}

func (s namedScope33) Email(value string) namedScope34 {
	return namedScope34{parent: s, value: value}
}

type namedScope35 struct {
	parent namedScope34
	value  int64
}

func (s namedScope34) Expires(value int64) namedScope35 {
	return namedScope35{parent: s, value: value}
}

type namedScope36 struct {
	parent namedScope35
	value  string
}

func (s namedScope35) InvitedBy(value string) namedScope36 {
	return namedScope36{parent: s, value: value}
}

type namedScope37 struct {
	parent namedScope36
	value  string
}

func (s namedScope36) Role(value string) namedScope37 {
	return namedScope37{parent: s, value: value}
}

type namedScope38 struct {
	parent byIDAndSlug
	value  string
}

func (s byIDAndSlug) CreatedAt(value string) namedScope38 {
	return namedScope38{parent: s, value: value}
}

type namedScope39 struct {
	parent namedScope38
	value  string
}

func (s namedScope38) Name(value string) namedScope39 {
	return namedScope39{parent: s, value: value}
}

type namedScope40 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Decision(value string) namedScope40 {
	return namedScope40{parent: s, value: value}
}

type namedScope41 struct {
	parent namedScope40
	value  string
}

func (s namedScope40) PayloadDigest(value string) namedScope41 {
	return namedScope41{parent: s, value: value}
}

type namedScope42 struct {
	parent namedScope41
	value  string
}

func (s namedScope41) Reviewer(value string) namedScope42 {
	return namedScope42{parent: s, value: value}
}

type namedScope43 struct {
	parent bySpaceIDAndSchemaID
	value  int64
}

func (s bySpaceIDAndSchemaID) Archived(value int64) namedScope43 {
	return namedScope43{parent: s, value: value}
}

type namedScope44 struct {
	parent namedScope43
	value  string
}

func (s namedScope43) AttributePath(value string) namedScope44 {
	return namedScope44{parent: s, value: value}
}

type namedScope45 struct {
	parent namedScope44
	value  int64
}

func (s namedScope44) Limit(value int64) namedScope45 {
	return namedScope45{parent: s, value: value}
}

type namedScope46 struct {
	parent namedScope43
	value  bool
}

func (s namedScope43) IncludeEntries(value bool) namedScope46 {
	return namedScope46{parent: s, value: value}
}

type namedScope47 struct {
	parent namedScope46
	value  string
}

func (s namedScope46) LinkedFrom(value string) namedScope47 {
	return namedScope47{parent: s, value: value}
}

type namedScope48 struct {
	parent namedScope47
	value  string
}

func (s namedScope47) LinkedTo(value string) namedScope48 {
	return namedScope48{parent: s, value: value}
}

type namedScope49 struct {
	parent namedScope48
	value  string
}

func (s namedScope48) TopicID(value string) namedScope49 {
	return namedScope49{parent: s, value: value}
}

type namedScope50 struct {
	parent bySpaceIDAndBeforeID
	value  int64
}

func (s bySpaceIDAndBeforeID) Archived(value int64) namedScope50 {
	return namedScope50{parent: s, value: value}
}

type namedScope51 struct {
	parent namedScope50
	value  sql.NullString
}

func (s namedScope50) BeforeTime(value sql.NullString) namedScope51 {
	return namedScope51{parent: s, value: value}
}

type namedScope52 struct {
	parent namedScope51
	value  int64
}

func (s namedScope51) Limit(value int64) namedScope52 {
	return namedScope52{parent: s, value: value}
}

type namedScope53 struct {
	parent namedScope43
	value  string
}

func (s namedScope43) BeforeID(value string) namedScope53 {
	return namedScope53{parent: s, value: value}
}

type namedScope54 struct {
	parent namedScope53
	value  sql.NullString
}

func (s namedScope53) BeforeTime(value sql.NullString) namedScope54 {
	return namedScope54{parent: s, value: value}
}

type namedScope55 struct {
	parent namedScope54
	value  int64
}

func (s namedScope54) Limit(value int64) namedScope55 {
	return namedScope55{parent: s, value: value}
}

type namedScope56 struct {
	parent namedScope0
	value  int64
}

func (s namedScope0) FailedCount(value int64) namedScope56 {
	return namedScope56{parent: s, value: value}
}

type namedScope57 struct {
	parent namedScope56
	value  string
}

func (s namedScope56) FinishedAt(value string) namedScope57 {
	return namedScope57{parent: s, value: value}
}

type namedScope58 struct {
	parent namedScope57
	value  string
}

func (s namedScope57) Phase(value string) namedScope58 {
	return namedScope58{parent: s, value: value}
}

type namedScope59 struct {
	parent namedScope58
	value  string
}

func (s namedScope58) State(value string) namedScope59 {
	return namedScope59{parent: s, value: value}
}

type namedScope60 struct {
	parent bySchemaIDAndID
	value  string
}

func (s bySchemaIDAndID) Entries(value string) namedScope60 {
	return namedScope60{parent: s, value: value}
}

type namedScope61 struct {
	parent namedScope60
	value  string
}

func (s namedScope60) IdentityKey(value string) namedScope61 {
	return namedScope61{parent: s, value: value}
}

type namedScope62 struct {
	parent namedScope61
	value  string
}

func (s namedScope61) TopicID(value string) namedScope62 {
	return namedScope62{parent: s, value: value}
}

type namedScope63 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Author(value string) namedScope63 {
	return namedScope63{parent: s, value: value}
}

type namedScope64 struct {
	parent namedScope63
	value  string
}

func (s namedScope63) CreatorPrincipal(value string) namedScope64 {
	return namedScope64{parent: s, value: value}
}

type namedScope65 struct {
	parent namedScope64
	value  string
}

func (s namedScope64) Kind(value string) namedScope65 {
	return namedScope65{parent: s, value: value}
}

type namedScope66 struct {
	parent namedScope65
	value  string
}

func (s namedScope65) Parent(value string) namedScope66 {
	return namedScope66{parent: s, value: value}
}

type namedScope67 struct {
	parent namedScope66
	value  string
}

func (s namedScope66) Title(value string) namedScope67 {
	return namedScope67{parent: s, value: value}
}

type namedScope68 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Config(value string) namedScope68 {
	return namedScope68{parent: s, value: value}
}

type namedScope69 struct {
	parent namedScope68
	value  string
}

func (s namedScope68) CreatedAt(value string) namedScope69 {
	return namedScope69{parent: s, value: value}
}

type namedScope70 struct {
	parent namedScope69
	value  string
}

func (s namedScope69) Name(value string) namedScope70 {
	return namedScope70{parent: s, value: value}
}

type namedScope71 struct {
	parent namedScope70
	value  string
}

func (s namedScope70) SourceType(value string) namedScope71 {
	return namedScope71{parent: s, value: value}
}

type namedScope72 struct {
	parent namedScope71
	value  string
}

func (s namedScope71) SyncCursor(value string) namedScope72 {
	return namedScope72{parent: s, value: value}
}

type namedScope73 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Blocks(value string) namedScope73 {
	return namedScope73{parent: s, value: value}
}

type namedScope74 struct {
	parent namedScope73
	value  string
}

func (s namedScope73) CreatedAt(value string) namedScope74 {
	return namedScope74{parent: s, value: value}
}

type namedScope75 struct {
	parent namedScope74
	value  string
}

func (s namedScope74) Properties(value string) namedScope75 {
	return namedScope75{parent: s, value: value}
}

type namedScope76 struct {
	parent namedScope75
	value  string
}

func (s namedScope75) SchemaKey(value string) namedScope76 {
	return namedScope76{parent: s, value: value}
}

type namedScope77 struct {
	parent namedScope76
	value  string
}

func (s namedScope76) Title(value string) namedScope77 {
	return namedScope77{parent: s, value: value}
}

type namedScope78 struct {
	parent namedScope33
	value  int64
}

func (s namedScope33) Expires(value int64) namedScope78 {
	return namedScope78{parent: s, value: value}
}

type namedScope79 struct {
	parent namedScope78
	value  string
}

func (s namedScope78) Label(value string) namedScope79 {
	return namedScope79{parent: s, value: value}
}

type namedScope80 struct {
	parent namedScope79
	value  string
}

func (s namedScope79) Scopes(value string) namedScope80 {
	return namedScope80{parent: s, value: value}
}

type namedScope81 struct {
	parent bySpaceIDAndSchemaID
	value  string
}

func (s bySpaceIDAndSchemaID) ItemKey(value string) namedScope81 {
	return namedScope81{parent: s, value: value}
}

type namedScope82 struct {
	parent namedScope81
	value  string
}

func (s namedScope81) Kind(value string) namedScope82 {
	return namedScope82{parent: s, value: value}
}

type namedScope83 struct {
	parent namedScope2
	value  string
}

func (s namedScope2) ItemID(value string) namedScope83 {
	return namedScope83{parent: s, value: value}
}

type namedScope84 struct {
	parent bySpaceIDAndModel
	value  []byte
}

func (s bySpaceIDAndModel) Embedding(value []byte) namedScope84 {
	return namedScope84{parent: s, value: value}
}

type namedScope85 struct {
	parent namedScope84
	value  int64
}

func (s namedScope84) ID(value int64) namedScope85 {
	return namedScope85{parent: s, value: value}
}

type namedScope86 struct {
	parent bySpaceIDAndPageKey
	value  string
}

func (s bySpaceIDAndPageKey) Anchor(value string) namedScope86 {
	return namedScope86{parent: s, value: value}
}

type namedScope87 struct {
	parent namedScope86
	value  string
}

func (s namedScope86) Cursor(value string) namedScope87 {
	return namedScope87{parent: s, value: value}
}

type namedScope88 struct {
	parent namedScope87
	value  string
}

func (s namedScope87) EntryID(value string) namedScope88 {
	return namedScope88{parent: s, value: value}
}

type namedScope89 struct {
	parent namedScope88
	value  string
}

func (s namedScope88) SourceID(value string) namedScope89 {
	return namedScope89{parent: s, value: value}
}

type namedScope90 struct {
	parent bySpaceIDAndChannel
	value  string
}

func (s bySpaceIDAndChannel) Cursor(value string) namedScope90 {
	return namedScope90{parent: s, value: value}
}

type namedScope91 struct {
	parent namedScope90
	value  string
}

func (s namedScope90) Item(value string) namedScope91 {
	return namedScope91{parent: s, value: value}
}

type namedScope92 struct {
	parent namedScope91
	value  string
}

func (s namedScope91) Payload(value string) namedScope92 {
	return namedScope92{parent: s, value: value}
}

type namedScope93 struct {
	parent namedScope92
	value  string
}

func (s namedScope92) Subject(value string) namedScope93 {
	return namedScope93{parent: s, value: value}
}

type namedScope94 struct {
	parent namedScope93
	value  []byte
}

func (s namedScope93) Visual(value []byte) namedScope94 {
	return namedScope94{parent: s, value: value}
}

type namedScope95 struct {
	parent bySpaceIDAndFromKey
	value  string
}

func (s bySpaceIDAndFromKey) Kind(value string) namedScope95 {
	return namedScope95{parent: s, value: value}
}

type namedScope96 struct {
	parent namedScope95
	value  string
}

func (s namedScope95) ToKey(value string) namedScope96 {
	return namedScope96{parent: s, value: value}
}

type namedScope97 struct {
	parent bySpaceIDAndModel
	value  string
}

func (s bySpaceIDAndModel) AssetRef(value string) namedScope97 {
	return namedScope97{parent: s, value: value}
}

type namedScope98 struct {
	parent namedScope97
	value  string
}

func (s namedScope97) AssetRefFilter(value string) namedScope98 {
	return namedScope98{parent: s, value: value}
}

type namedScope99 struct {
	parent namedScope98
	value  []byte
}

func (s namedScope98) Embedding(value []byte) namedScope99 {
	return namedScope99{parent: s, value: value}
}

type namedScope100 struct {
	parent namedScope99
	value  int64
}

func (s namedScope99) ID(value int64) namedScope100 {
	return namedScope100{parent: s, value: value}
}

type namedScope101 struct {
	parent bySpaceIDAndSchemaID
	value  string
}

func (s bySpaceIDAndSchemaID) Label(value string) namedScope101 {
	return namedScope101{parent: s, value: value}
}

type namedScope102 struct {
	parent namedScope101
	value  string
}

func (s namedScope101) PropertyKey(value string) namedScope102 {
	return namedScope102{parent: s, value: value}
}

type namedScope103 struct {
	parent bySpaceIDAndSchemaID
	value  string
}

func (s bySpaceIDAndSchemaID) BlockKey(value string) namedScope103 {
	return namedScope103{parent: s, value: value}
}

type namedScope104 struct {
	parent namedScope103
	value  string
}

func (s namedScope103) Label(value string) namedScope104 {
	return namedScope104{parent: s, value: value}
}

type namedScope105 struct {
	parent bySpaceIDAndPageKey
	value  string
}

func (s bySpaceIDAndPageKey) IdentityKey(value string) namedScope105 {
	return namedScope105{parent: s, value: value}
}

type namedScope106 struct {
	parent namedScope105
	value  string
}

func (s namedScope105) SchemaID(value string) namedScope106 {
	return namedScope106{parent: s, value: value}
}

type namedScope107 struct {
	parent namedScope106
	value  string
}

func (s namedScope106) TopicID(value string) namedScope107 {
	return namedScope107{parent: s, value: value}
}

type namedScope108 struct {
	parent byDigestAndExternalID
	value  string
}

func (s byDigestAndExternalID) Parser(value string) namedScope108 {
	return namedScope108{parent: s, value: value}
}

type namedScope109 struct {
	parent namedScope108
	value  string
}

func (s namedScope108) Revision(value string) namedScope109 {
	return namedScope109{parent: s, value: value}
}

type namedScope110 struct {
	parent namedScope109
	value  string
}

func (s namedScope109) SourceID(value string) namedScope110 {
	return namedScope110{parent: s, value: value}
}

type namedScope111 struct {
	parent bySourceIDAndExternalID
	value  int64
}

func (s bySourceIDAndExternalID) Ordinal(value int64) namedScope111 {
	return namedScope111{parent: s, value: value}
}

type namedScope112 struct {
	parent namedScope111
	value  string
}

func (s namedScope111) OriginalDigest(value string) namedScope112 {
	return namedScope112{parent: s, value: value}
}

type namedScope113 struct {
	parent namedScope112
	value  string
}

func (s namedScope112) Revision(value string) namedScope113 {
	return namedScope113{parent: s, value: value}
}

type namedScope114 struct {
	parent namedScope24
	value  string
}

func (s namedScope24) Detail(value string) namedScope114 {
	return namedScope114{parent: s, value: value}
}

type namedScope115 struct {
	parent namedScope114
	value  string
}

func (s namedScope114) DocumentID(value string) namedScope115 {
	return namedScope115{parent: s, value: value}
}

type namedScope116 struct {
	parent namedScope115
	value  string
}

func (s namedScope115) Revision(value string) namedScope116 {
	return namedScope116{parent: s, value: value}
}

type namedScope117 struct {
	parent namedScope116
	value  string
}

func (s namedScope116) TopicID(value string) namedScope117 {
	return namedScope117{parent: s, value: value}
}

type namedScope118 struct {
	parent bySourceIDAndSchemaID
	value  string
}

func (s bySourceIDAndSchemaID) Cursor(value string) namedScope118 {
	return namedScope118{parent: s, value: value}
}

type namedScope119 struct {
	parent namedScope118
	value  string
}

func (s namedScope118) PageID(value string) namedScope119 {
	return namedScope119{parent: s, value: value}
}

type namedScope120 struct {
	parent namedScope119
	value  int64
}

func (s namedScope119) PageVersion(value int64) namedScope120 {
	return namedScope120{parent: s, value: value}
}

type namedScope121 struct {
	parent namedScope120
	value  string
}

func (s namedScope120) RouteKey(value string) namedScope121 {
	return namedScope121{parent: s, value: value}
}

type namedScope122 struct {
	parent namedScope121
	value  int64
}

func (s namedScope121) SchemaVersion(value int64) namedScope122 {
	return namedScope122{parent: s, value: value}
}

type namedScope123 struct {
	parent bySpaceIDAndActor
	value  string
}

func (s bySpaceIDAndActor) Action(value string) namedScope123 {
	return namedScope123{parent: s, value: value}
}

type namedScope124 struct {
	parent namedScope123
	value  string
}

func (s namedScope123) TargetID(value string) namedScope124 {
	return namedScope124{parent: s, value: value}
}

type namedScope125 struct {
	parent bySourceIDAndCursor
	value  string
}

func (s bySourceIDAndCursor) Issue(value string) namedScope125 {
	return namedScope125{parent: s, value: value}
}

type namedScope126 struct {
	parent namedScope125
	value  string
}

func (s namedScope125) Parser(value string) namedScope126 {
	return namedScope126{parent: s, value: value}
}

type namedScope127 struct {
	parent namedScope126
	value  string
}

func (s namedScope126) Payload(value string) namedScope127 {
	return namedScope127{parent: s, value: value}
}

type namedScope128 struct {
	parent byParentIDAndExternalID
	value  string
}

func (s byParentIDAndExternalID) Container(value string) namedScope128 {
	return namedScope128{parent: s, value: value}
}

type namedScope129 struct {
	parent namedScope128
	value  string
}

func (s namedScope128) Kind(value string) namedScope129 {
	return namedScope129{parent: s, value: value}
}

type namedScope130 struct {
	parent namedScope129
	value  string
}

func (s namedScope129) RemoteCursor(value string) namedScope130 {
	return namedScope130{parent: s, value: value}
}

type namedScope131 struct {
	parent namedScope130
	value  string
}

func (s namedScope130) SourceID(value string) namedScope131 {
	return namedScope131{parent: s, value: value}
}

type namedScope132 struct {
	parent bySourceIDAndExternalID
	value  string
}

func (s bySourceIDAndExternalID) Parser(value string) namedScope132 {
	return namedScope132{parent: s, value: value}
}

type namedScope133 struct {
	parent namedScope132
	value  string
}

func (s namedScope132) Revision(value string) namedScope133 {
	return namedScope133{parent: s, value: value}
}

type namedScope134 struct {
	parent bySpaceIDAndPageKeys
	value  bool
}

func (s bySpaceIDAndPageKeys) AllPages(value bool) namedScope134 {
	return namedScope134{parent: s, value: value}
}

type namedScope135 struct {
	parent namedScope134
	value  bool
}

func (s namedScope134) IncludeSummaries(value bool) namedScope135 {
	return namedScope135{parent: s, value: value}
}

type namedScope136 struct {
	parent namedScope135
	value  string
}

func (s namedScope135) StatementFence(value string) namedScope136 {
	return namedScope136{parent: s, value: value}
}

type namedScope137 struct {
	parent bySpaceIDAndSchemaID
	value  string
}

func (s bySpaceIDAndSchemaID) Strategy(value string) namedScope137 {
	return namedScope137{parent: s, value: value}
}

type namedScope138 struct {
	parent namedScope137
	value  string
}

func (s namedScope137) TargetID(value string) namedScope138 {
	return namedScope138{parent: s, value: value}
}

type namedScope139 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) FolderID(value string) namedScope139 {
	return namedScope139{parent: s, value: value}
}

type namedScope140 struct {
	parent namedScope139
	value  sql.NullString
}

func (s namedScope139) Scope(value sql.NullString) namedScope140 {
	return namedScope140{parent: s, value: value}
}

type namedScope141 struct {
	parent bySpaceIDAndSourceID
	value  string
}

func (s bySpaceIDAndSourceID) AssetID(value string) namedScope141 {
	return namedScope141{parent: s, value: value}
}

type namedScope142 struct {
	parent namedScope141
	value  string
}

func (s namedScope141) Cursor(value string) namedScope142 {
	return namedScope142{parent: s, value: value}
}

type namedScope143 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Name(value string) namedScope143 {
	return namedScope143{parent: s, value: value}
}

type namedScope144 struct {
	parent namedScope143
	value  string
}

func (s namedScope143) SyncCursor(value string) namedScope144 {
	return namedScope144{parent: s, value: value}
}

type namedScope145 struct {
	parent namedScope144
	value  string
}

func (s namedScope144) UpdatedAt(value string) namedScope145 {
	return namedScope145{parent: s, value: value}
}

type namedScope146 struct {
	parent bySourceIDAndCursor
	value  string
}

func (s bySourceIDAndCursor) Attributes(value string) namedScope146 {
	return namedScope146{parent: s, value: value}
}

type namedScope147 struct {
	parent namedScope146
	value  string
}

func (s namedScope146) Name(value string) namedScope147 {
	return namedScope147{parent: s, value: value}
}

type namedScope148 struct {
	parent namedScope147
	value  string
}

func (s namedScope147) SourceType(value string) namedScope148 {
	return namedScope148{parent: s, value: value}
}

type namedScope149 struct {
	parent bySpaceIDAndDigest
	value  string
}

func (s bySpaceIDAndDigest) ExternalID(value string) namedScope149 {
	return namedScope149{parent: s, value: value}
}

type namedScope150 struct {
	parent namedScope149
	value  string
}

func (s namedScope149) Filename(value string) namedScope150 {
	return namedScope150{parent: s, value: value}
}

type namedScope151 struct {
	parent namedScope150
	value  string
}

func (s namedScope150) Revision(value string) namedScope151 {
	return namedScope151{parent: s, value: value}
}

type namedScope152 struct {
	parent namedScope151
	value  string
}

func (s namedScope151) SourceID(value string) namedScope152 {
	return namedScope152{parent: s, value: value}
}

type namedScope153 struct {
	parent bySourceIDAndOrigin
	value  string
}

func (s bySourceIDAndOrigin) Asset(value string) namedScope153 {
	return namedScope153{parent: s, value: value}
}

type namedScope154 struct {
	parent namedScope153
	value  string
}

func (s namedScope153) Content(value string) namedScope154 {
	return namedScope154{parent: s, value: value}
}

type namedScope155 struct {
	parent namedScope154
	value  string
}

func (s namedScope154) Cursor(value string) namedScope155 {
	return namedScope155{parent: s, value: value}
}

type namedScope156 struct {
	parent namedScope68
	value  string
}

func (s namedScope68) Name(value string) namedScope156 {
	return namedScope156{parent: s, value: value}
}

type namedScope157 struct {
	parent namedScope156
	value  string
}

func (s namedScope156) SyncCursor(value string) namedScope157 {
	return namedScope157{parent: s, value: value}
}

type namedScope158 struct {
	parent namedScope157
	value  string
}

func (s namedScope157) UpdatedAt(value string) namedScope158 {
	return namedScope158{parent: s, value: value}
}

type namedScope159 struct {
	parent bySpaceIDAndDigest
	value  string
}

func (s bySpaceIDAndDigest) AssetID(value string) namedScope159 {
	return namedScope159{parent: s, value: value}
}

type namedScope160 struct {
	parent namedScope159
	value  string
}

func (s namedScope159) Cursor(value string) namedScope160 {
	return namedScope160{parent: s, value: value}
}

type namedScope161 struct {
	parent namedScope160
	value  string
}

func (s namedScope160) SourceID(value string) namedScope161 {
	return namedScope161{parent: s, value: value}
}

type namedScope162 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Phase(value string) namedScope162 {
	return namedScope162{parent: s, value: value}
}

type namedScope163 struct {
	parent namedScope162
	value  string
}

func (s namedScope162) StartedAt(value string) namedScope163 {
	return namedScope163{parent: s, value: value}
}

type namedScope164 struct {
	parent namedScope163
	value  string
}

func (s namedScope163) State(value string) namedScope164 {
	return namedScope164{parent: s, value: value}
}

type namedScope165 struct {
	parent bySpaceIDAndDigest
	value  string
}

func (s bySpaceIDAndDigest) Cursor(value string) namedScope165 {
	return namedScope165{parent: s, value: value}
}

type namedScope166 struct {
	parent namedScope165
	value  string
}

func (s namedScope165) Filename(value string) namedScope166 {
	return namedScope166{parent: s, value: value}
}

type namedScope167 struct {
	parent namedScope166
	value  string
}

func (s namedScope166) MimeType(value string) namedScope167 {
	return namedScope167{parent: s, value: value}
}

type namedScope168 struct {
	parent namedScope167
	value  string
}

func (s namedScope167) Parser(value string) namedScope168 {
	return namedScope168{parent: s, value: value}
}

type namedScope169 struct {
	parent namedScope168
	value  string
}

func (s namedScope168) SourceID(value string) namedScope169 {
	return namedScope169{parent: s, value: value}
}

type namedScope170 struct {
	parent bySpaceIDAndSourceSchema
	value  string
}

func (s bySpaceIDAndSourceSchema) ConsumerSchema(value string) namedScope170 {
	return namedScope170{parent: s, value: value}
}

type namedScope171 struct {
	parent namedScope170
	value  string
}

func (s namedScope170) OwnerID(value string) namedScope171 {
	return namedScope171{parent: s, value: value}
}

type namedScope172 struct {
	parent namedScope171
	value  string
}

func (s namedScope171) SlotID(value string) namedScope172 {
	return namedScope172{parent: s, value: value}
}

type namedScope173 struct {
	parent namedScope172
	value  string
}

func (s namedScope172) SlotKind(value string) namedScope173 {
	return namedScope173{parent: s, value: value}
}

type namedScope174 struct {
	parent bySpaceIDAndID
	value  string
}

func (s bySpaceIDAndID) Parent(value string) namedScope174 {
	return namedScope174{parent: s, value: value}
}

type namedScope175 struct {
	parent namedScope174
	value  string
}

func (s namedScope174) Title(value string) namedScope175 {
	return namedScope175{parent: s, value: value}
}

type namedScope176 struct {
	parent byItemIDAndClient
	value  string
}

func (s byItemIDAndClient) Author(value string) namedScope176 {
	return namedScope176{parent: s, value: value}
}

type namedScope177 struct {
	parent namedScope176
	value  string
}

func (s namedScope176) Focus(value string) namedScope177 {
	return namedScope177{parent: s, value: value}
}

type namedScope178 struct {
	parent namedScope120
	value  int64
}

func (s namedScope120) SchemaVersion(value int64) namedScope178 {
	return namedScope178{parent: s, value: value}
}

type namedScope179 struct {
	parent bySpaceIDAndPageKey
	value  string
}

func (s bySpaceIDAndPageKey) Author(value string) namedScope179 {
	return namedScope179{parent: s, value: value}
}

type namedScope180 struct {
	parent namedScope179
	value  string
}

func (s namedScope179) Decision(value string) namedScope180 {
	return namedScope180{parent: s, value: value}
}

type namedScope181 struct {
	parent namedScope180
	value  string
}

func (s namedScope180) EntryID(value string) namedScope181 {
	return namedScope181{parent: s, value: value}
}

type namedScope182 struct {
	parent namedScope181
	value  string
}

func (s namedScope181) Fingerprint(value string) namedScope182 {
	return namedScope182{parent: s, value: value}
}

type namedScope183 struct {
	parent namedScope182
	value  string
}

func (s namedScope182) Reason(value string) namedScope183 {
	return namedScope183{parent: s, value: value}
}

func (s namedScope1) AbandonRun(ctx context.Context, db queries.Querier) error {
	return db.AbandonRun(ctx, queries.AbandonRunParams{
		ErrorSummary: s.parent.value,
		FinishedAt:   s.value,
		ID:           s.parent.parent.secondary,
		SpaceID:      s.parent.parent.primary,
	})
}

func (s namedScope6) AddCaseEvent(ctx context.Context, db queries.Querier) error {
	return db.AddCaseEvent(ctx, queries.AddCaseEventParams{
		CaseID:        s.parent.parent.parent.parent.value,
		Cursor:        s.parent.parent.parent.value,
		EventID:       s.parent.parent.value,
		Origin:        s.parent.parent.parent.parent.parent.secondary,
		PayloadDigest: s.parent.value,
		SpaceID:       s.parent.parent.parent.parent.parent.primary,
		TokenID:       s.value,
	})
}

func (s namedScope10) AddChange(ctx context.Context, db queries.Querier) error {
	return db.AddChange(ctx, queries.AddChangeParams{
		EntryID:   s.parent.parent.parent.value,
		Operation: s.parent.parent.value,
		PageKey:   s.parent.parent.parent.parent.secondary,
		Reason:    s.parent.value,
		RunID:     s.value,
		SpaceID:   s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope15) AddIssue(ctx context.Context, db queries.Querier) error {
	return db.AddIssue(ctx, queries.AddIssueParams{
		Detail:   s.parent.parent.parent.parent.value,
		Evidence: s.parent.parent.parent.value,
		Kind:     s.parent.parent.value,
		PageKey:  s.parent.parent.parent.parent.parent.secondary,
		SchemaID: s.parent.value,
		SourceID: s.value,
		SpaceID:  s.parent.parent.parent.parent.parent.primary,
	})
}

func (s namedScope17) CancelInvitation(ctx context.Context, db queries.Querier) (sql.Result, error) {
	return db.CancelInvitation(ctx, queries.CancelInvitationParams{
		ActorRole: s.parent.value,
		ID:        s.parent.parent.secondary,
		InvitedBy: s.value,
		SpaceID:   s.parent.parent.primary,
	})
}

func (s namedScope19) CaseAccess(ctx context.Context, db queries.Querier) (queries.CaseAccessRow, error) {
	return db.CaseAccess(ctx, queries.CaseAccessParams{
		Digest:   s.parent.parent.secondary,
		FolderID: s.parent.value,
		Scope:    s.value,
		SpaceID:  s.parent.parent.primary,
	})
}

func (s namedScope20) CaseEvent(ctx context.Context, db queries.Querier) (queries.CaseEventRow, error) {
	return db.CaseEvent(ctx, queries.CaseEventParams{
		CaseID:  s.parent.value,
		EventID: s.value,
		Origin:  s.parent.parent.secondary,
		SpaceID: s.parent.parent.primary,
	})
}

func (s namedScope20) CaseProposal(ctx context.Context, db queries.Querier) (queries.CaseProposalRow, error) {
	return db.CaseProposal(ctx, queries.CaseProposalParams{
		CaseID:  s.parent.value,
		EventID: s.value,
		Origin:  s.parent.parent.secondary,
		SpaceID: s.parent.parent.primary,
	})
}

func (s namedScope23) CheckpointRun(ctx context.Context, db queries.Querier) (int64, error) {
	return db.CheckpointRun(ctx, queries.CheckpointRunParams{
		ChangedCount:     s.parent.parent.value,
		ID:               s.parent.parent.parent.secondary,
		PublicationCount: s.parent.value,
		SpaceID:          s.parent.parent.parent.primary,
		WithdrawnCount:   s.value,
	})
}

func (s namedScope27) CloseObligation(ctx context.Context, db queries.Querier) error {
	return db.CloseObligation(ctx, queries.CloseObligationParams{
		Attempt:    s.parent.parent.parent.value,
		DocumentID: s.parent.parent.value,
		Revision:   s.parent.value,
		SourceID:   s.parent.parent.parent.parent.secondary,
		SpaceID:    s.parent.parent.parent.parent.primary,
		TopicID:    s.value,
	})
}

func (s namedScope30) CommitGeneration(ctx context.Context, db queries.Querier) (int64, error) {
	return db.CommitGeneration(ctx, queries.CommitGenerationParams{
		ActiveRun:       s.parent.parent.parent.secondary,
		Generation:      s.parent.parent.value,
		InputGeneration: s.parent.value,
		PermissionEpoch: s.value,
		SpaceID:         s.parent.parent.parent.primary,
	})
}

func (s namedScope32) CopyFile(ctx context.Context, db queries.Querier) error {
	return db.CopyFile(ctx, queries.CopyFileParams{
		Cursor:         s.parent.value,
		PreviousCursor: s.value,
		SourceID:       s.parent.parent.secondary,
		SpaceID:        s.parent.parent.primary,
	})
}

func (s namedScope37) CreateInvitation(ctx context.Context, db queries.Querier) error {
	return db.CreateInvitation(ctx, queries.CreateInvitationParams{
		Digest:    s.parent.parent.parent.parent.value,
		Email:     s.parent.parent.parent.value,
		Expires:   s.parent.parent.value,
		ID:        s.parent.parent.parent.parent.parent.secondary,
		InvitedBy: s.parent.value,
		Role:      s.value,
		SpaceID:   s.parent.parent.parent.parent.parent.primary,
	})
}

func (s namedScope39) CreatePersonalSpace(ctx context.Context, db queries.Querier) error {
	return db.CreatePersonalSpace(ctx, queries.CreatePersonalSpaceParams{
		CreatedAt: s.parent.value,
		ID:        s.parent.parent.primary,
		Name:      s.value,
		Slug:      s.parent.parent.secondary,
	})
}

func (s namedScope42) DecideCase(ctx context.Context, db queries.Querier) (string, error) {
	return db.DecideCase(ctx, queries.DecideCaseParams{
		Decision:      s.parent.parent.value,
		ID:            s.parent.parent.parent.secondary,
		PayloadDigest: s.parent.value,
		Reviewer:      s.value,
		SpaceID:       s.parent.parent.parent.primary,
	})
}

func (s namedScope45) DirectoryFacetValues(ctx context.Context, db queries.Querier) ([]queries.DirectoryFacetValuesRow, error) {
	return db.DirectoryFacetValues(ctx, queries.DirectoryFacetValuesParams{
		Archived:      s.parent.parent.value,
		AttributePath: s.parent.value,
		Limit:         s.value,
		SchemaID:      s.parent.parent.parent.secondary,
		SpaceID:       s.parent.parent.parent.primary,
	})
}

func (s namedScope49) DirectoryTopic(ctx context.Context, db queries.Querier) ([]queries.DirectoryTopicRow, error) {
	return db.DirectoryTopic(ctx, queries.DirectoryTopicParams{
		Archived:       s.parent.parent.parent.parent.value,
		IncludeEntries: s.parent.parent.parent.value,
		LinkedFrom:     s.parent.parent.value,
		LinkedTo:       s.parent.value,
		SchemaID:       s.parent.parent.parent.parent.parent.secondary,
		SpaceID:        s.parent.parent.parent.parent.parent.primary,
		TopicID:        s.value,
	})
}

func (s namedScope52) DirectoryWindow(ctx context.Context, db queries.Querier) ([]queries.DirectoryWindowRow, error) {
	return db.DirectoryWindow(ctx, queries.DirectoryWindowParams{
		Archived:   s.parent.parent.value,
		BeforeID:   s.parent.parent.parent.secondary,
		BeforeTime: s.parent.value,
		Limit:      s.value,
		SpaceID:    s.parent.parent.parent.primary,
	})
}

func (s namedScope55) DirectoryWindowType(ctx context.Context, db queries.Querier) ([]queries.DirectoryWindowTypeRow, error) {
	return db.DirectoryWindowType(ctx, queries.DirectoryWindowTypeParams{
		Archived:   s.parent.parent.parent.value,
		BeforeID:   s.parent.parent.value,
		BeforeTime: s.parent.value,
		Limit:      s.value,
		SchemaID:   s.parent.parent.parent.parent.secondary,
		SpaceID:    s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope59) FinishRefreshRun(ctx context.Context, db queries.Querier) (int64, error) {
	return db.FinishRefreshRun(ctx, queries.FinishRefreshRunParams{
		ErrorSummary: s.parent.parent.parent.parent.value,
		FailedCount:  s.parent.parent.parent.value,
		FinishedAt:   s.parent.parent.value,
		ID:           s.parent.parent.parent.parent.parent.secondary,
		Phase:        s.parent.value,
		SpaceID:      s.parent.parent.parent.parent.parent.primary,
		State:        s.value,
	})
}

func (s namedScope62) InitializePage(ctx context.Context, db queries.Querier) error {
	return db.InitializePage(ctx, queries.InitializePageParams{
		Entries:     s.parent.parent.value,
		ID:          s.parent.parent.parent.secondary,
		IdentityKey: s.parent.value,
		SchemaID:    s.parent.parent.parent.primary,
		TopicID:     s.value,
	})
}

func (s namedScope67) InsertLibraryItem(ctx context.Context, db queries.Querier) error {
	return db.InsertLibraryItem(ctx, queries.InsertLibraryItemParams{
		Author:           s.parent.parent.parent.parent.value,
		CreatorPrincipal: s.parent.parent.parent.value,
		ID:               s.parent.parent.parent.parent.parent.secondary,
		Kind:             s.parent.parent.value,
		Parent:           s.parent.value,
		SpaceID:          s.parent.parent.parent.parent.parent.primary,
		Title:            s.value,
	})
}

func (s namedScope72) InsertLibrarySource(ctx context.Context, db queries.Querier) error {
	return db.InsertLibrarySource(ctx, queries.InsertLibrarySourceParams{
		Config:     s.parent.parent.parent.parent.value,
		CreatedAt:  s.parent.parent.parent.value,
		ID:         s.parent.parent.parent.parent.parent.secondary,
		Name:       s.parent.parent.value,
		SourceType: s.parent.value,
		SpaceID:    s.parent.parent.parent.parent.parent.primary,
		SyncCursor: s.value,
	})
}

func (s namedScope77) InsertStarterSchema(ctx context.Context, db queries.Querier) error {
	return db.InsertStarterSchema(ctx, queries.InsertStarterSchemaParams{
		Blocks:     s.parent.parent.parent.parent.value,
		CreatedAt:  s.parent.parent.parent.value,
		ID:         s.parent.parent.parent.parent.parent.secondary,
		Properties: s.parent.parent.value,
		SchemaKey:  s.parent.value,
		SpaceID:    s.parent.parent.parent.parent.parent.primary,
		Title:      s.value,
	})
}

func (s namedScope80) IssueAgentToken(ctx context.Context, db queries.Querier) error {
	return db.IssueAgentToken(ctx, queries.IssueAgentTokenParams{
		Digest:  s.parent.parent.parent.value,
		Expires: s.parent.parent.value,
		ID:      s.parent.parent.parent.parent.secondary,
		Label:   s.parent.value,
		Scopes:  s.value,
		SpaceID: s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope48) Listing(ctx context.Context, db queries.Querier) ([]queries.ListingRow, error) {
	return db.Listing(ctx, queries.ListingParams{
		Archived:       s.parent.parent.parent.value,
		IncludeEntries: s.parent.parent.value,
		LinkedFrom:     s.parent.value,
		LinkedTo:       s.value,
		SchemaID:       s.parent.parent.parent.parent.secondary,
		SpaceID:        s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope82) MarkRetiredKey(ctx context.Context, db queries.Querier) error {
	return db.MarkRetiredKey(ctx, queries.MarkRetiredKeyParams{
		ItemKey:  s.parent.value,
		Kind:     s.value,
		SchemaID: s.parent.parent.secondary,
		SpaceID:  s.parent.parent.primary,
	})
}

func (s namedScope83) NewCase(ctx context.Context, db queries.Querier) error {
	return db.NewCase(ctx, queries.NewCaseParams{
		CaseID:  s.parent.value,
		ItemID:  s.value,
		Origin:  s.parent.parent.secondary,
		SpaceID: s.parent.parent.primary,
	})
}

func (s namedScope85) NewEmbedding(ctx context.Context, db queries.Querier) error {
	return db.NewEmbedding(ctx, queries.NewEmbeddingParams{
		Embedding: s.parent.value,
		ID:        s.value,
		Model:     s.parent.parent.secondary,
		SpaceID:   s.parent.parent.primary,
	})
}

func (s namedScope89) NewEvidence(ctx context.Context, db queries.Querier) error {
	return db.NewEvidence(ctx, queries.NewEvidenceParams{
		Anchor:   s.parent.parent.parent.value,
		Cursor:   s.parent.parent.value,
		EntryID:  s.parent.value,
		PageKey:  s.parent.parent.parent.parent.secondary,
		SourceID: s.value,
		SpaceID:  s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope94) NewFragment(ctx context.Context, db queries.Querier) (int64, error) {
	return db.NewFragment(ctx, queries.NewFragmentParams{
		Channel: s.parent.parent.parent.parent.parent.secondary,
		Cursor:  s.parent.parent.parent.parent.value,
		Item:    s.parent.parent.parent.value,
		Payload: s.parent.parent.value,
		SpaceID: s.parent.parent.parent.parent.parent.primary,
		Subject: s.parent.value,
		Visual:  s.value,
	})
}

func (s namedScope96) NewLink(ctx context.Context, db queries.Querier) error {
	return db.NewLink(ctx, queries.NewLinkParams{
		FromKey: s.parent.parent.secondary,
		Kind:    s.parent.value,
		SpaceID: s.parent.parent.primary,
		ToKey:   s.value,
	})
}

func (s namedScope100) NewMediaEmbedding(ctx context.Context, db queries.Querier) error {
	return db.NewMediaEmbedding(ctx, queries.NewMediaEmbeddingParams{
		AssetRef:       s.parent.parent.parent.value,
		AssetRefFilter: s.parent.parent.value,
		Embedding:      s.parent.value,
		ID:             s.value,
		Model:          s.parent.parent.parent.parent.secondary,
		SpaceID:        s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope102) NewPropertyName(ctx context.Context, db queries.Querier) error {
	return db.NewPropertyName(ctx, queries.NewPropertyNameParams{
		Label:       s.parent.value,
		PropertyKey: s.value,
		SchemaID:    s.parent.parent.secondary,
		SpaceID:     s.parent.parent.primary,
	})
}

func (s namedScope104) NewSectionName(ctx context.Context, db queries.Querier) error {
	return db.NewSectionName(ctx, queries.NewSectionNameParams{
		BlockKey: s.parent.value,
		Label:    s.value,
		SchemaID: s.parent.parent.secondary,
		SpaceID:  s.parent.parent.primary,
	})
}

func (s namedScope107) NewTopic(ctx context.Context, db queries.Querier) error {
	return db.NewTopic(ctx, queries.NewTopicParams{
		IdentityKey: s.parent.parent.value,
		PageKey:     s.parent.parent.parent.secondary,
		SchemaID:    s.parent.value,
		SpaceID:     s.parent.parent.parent.primary,
		TopicID:     s.value,
	})
}

func (s namedScope110) NoteParse(ctx context.Context, db queries.Querier) error {
	return db.NoteParse(ctx, queries.NoteParseParams{
		Digest:     s.parent.parent.parent.primary,
		ExternalID: s.parent.parent.parent.secondary,
		Parser:     s.parent.parent.value,
		Revision:   s.parent.value,
		SourceID:   s.value,
	})
}

func (s namedScope113) NoteRemote(ctx context.Context, db queries.Querier) error {
	return db.NoteRemote(ctx, queries.NoteRemoteParams{
		ExternalID:     s.parent.parent.parent.secondary,
		Ordinal:        s.parent.parent.value,
		OriginalDigest: s.parent.value,
		Revision:       s.value,
		SourceID:       s.parent.parent.parent.primary,
	})
}

func (s namedScope117) OpenObligation(ctx context.Context, db queries.Querier) error {
	return db.OpenObligation(ctx, queries.OpenObligationParams{
		Attempt:    s.parent.parent.parent.parent.value,
		Detail:     s.parent.parent.parent.value,
		DocumentID: s.parent.parent.value,
		Revision:   s.parent.value,
		SourceID:   s.parent.parent.parent.parent.parent.secondary,
		SpaceID:    s.parent.parent.parent.parent.parent.primary,
		TopicID:    s.value,
	})
}

func (s namedScope122) PublishRoute(ctx context.Context, db queries.Querier) error {
	return db.PublishRoute(ctx, queries.PublishRouteParams{
		Cursor:        s.parent.parent.parent.parent.value,
		PageID:        s.parent.parent.parent.value,
		PageVersion:   s.parent.parent.value,
		RouteKey:      s.parent.value,
		SchemaID:      s.parent.parent.parent.parent.parent.secondary,
		SchemaVersion: s.value,
		SourceID:      s.parent.parent.parent.parent.parent.primary,
	})
}

func (s namedScope124) RecordAuditEvent(ctx context.Context, db queries.Querier) error {
	return db.RecordAuditEvent(ctx, queries.RecordAuditEventParams{
		Action:   s.parent.value,
		Actor:    s.parent.parent.secondary,
		SpaceID:  s.parent.parent.primary,
		TargetID: s.value,
	})
}

func (s namedScope127) RecordStatements(ctx context.Context, db queries.Querier) error {
	return db.RecordStatements(ctx, queries.RecordStatementsParams{
		Cursor:   s.parent.parent.parent.secondary,
		Issue:    s.parent.parent.value,
		Parser:   s.parent.value,
		Payload:  s.value,
		SourceID: s.parent.parent.parent.primary,
	})
}

func (s namedScope131) RegisterMirror(ctx context.Context, db queries.Querier) error {
	return db.RegisterMirror(ctx, queries.RegisterMirrorParams{
		Container:    s.parent.parent.parent.value,
		ExternalID:   s.parent.parent.parent.parent.secondary,
		Kind:         s.parent.parent.value,
		ParentID:     s.parent.parent.parent.parent.primary,
		RemoteCursor: s.parent.value,
		SourceID:     s.value,
	})
}

func (s namedScope133) RemoteDigest(ctx context.Context, db queries.Querier) (queries.RemoteDigestRow, error) {
	return db.RemoteDigest(ctx, queries.RemoteDigestParams{
		ExternalID: s.parent.parent.secondary,
		Parser:     s.parent.value,
		Revision:   s.value,
		SourceID:   s.parent.parent.primary,
	})
}

func (s namedScope107) RenameTopic(ctx context.Context, db queries.Querier) error {
	return db.RenameTopic(ctx, queries.RenameTopicParams{
		IdentityKey: s.parent.parent.value,
		PageKey:     s.parent.parent.parent.secondary,
		SchemaID:    s.parent.value,
		SpaceID:     s.parent.parent.parent.primary,
		TopicID:     s.value,
	})
}

func (s namedScope136) RestrictedLinks(ctx context.Context, db queries.Querier) ([]queries.RestrictedLinksRow, error) {
	return db.RestrictedLinks(ctx, queries.RestrictedLinksParams{
		AllPages:         s.parent.parent.value,
		IncludeSummaries: s.parent.value,
		PageKeys:         s.parent.parent.parent.secondary,
		SpaceID:          s.parent.parent.parent.primary,
		StatementFence:   s.value,
	})
}

func (s namedScope138) Retire(ctx context.Context, db queries.Querier) error {
	return db.Retire(ctx, queries.RetireParams{
		SchemaID: s.parent.parent.secondary,
		SpaceID:  s.parent.parent.primary,
		Strategy: s.parent.value,
		TargetID: s.value,
	})
}

func (s namedScope140) ReviewCaseGrant(ctx context.Context, db queries.Querier) (queries.ReviewCaseGrantRow, error) {
	return db.ReviewCaseGrant(ctx, queries.ReviewCaseGrantParams{
		FolderID: s.parent.value,
		ID:       s.parent.parent.secondary,
		Scope:    s.value,
		SpaceID:  s.parent.parent.primary,
	})
}

func (s namedScope142) RevokeMedia(ctx context.Context, db queries.Querier) error {
	return db.RevokeMedia(ctx, queries.RevokeMediaParams{
		AssetID:  s.parent.value,
		Cursor:   s.value,
		SourceID: s.parent.parent.secondary,
		SpaceID:  s.parent.parent.primary,
	})
}

func (s namedScope145) SaveDocumentCursor(ctx context.Context, db queries.Querier) error {
	return db.SaveDocumentCursor(ctx, queries.SaveDocumentCursorParams{
		ID:         s.parent.parent.parent.secondary,
		Name:       s.parent.parent.value,
		SpaceID:    s.parent.parent.parent.primary,
		SyncCursor: s.parent.value,
		UpdatedAt:  s.value,
	})
}

func (s namedScope148) SaveMetadata(ctx context.Context, db queries.Querier) error {
	return db.SaveMetadata(ctx, queries.SaveMetadataParams{
		Attributes: s.parent.parent.value,
		Cursor:     s.parent.parent.parent.secondary,
		Name:       s.parent.value,
		SourceID:   s.parent.parent.parent.primary,
		SourceType: s.value,
	})
}

func (s namedScope152) SaveReceipt(ctx context.Context, db queries.Querier) error {
	return db.SaveReceipt(ctx, queries.SaveReceiptParams{
		Digest:     s.parent.parent.parent.parent.secondary,
		ExternalID: s.parent.parent.parent.value,
		Filename:   s.parent.parent.value,
		Revision:   s.parent.value,
		SourceID:   s.value,
		SpaceID:    s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope155) SaveSourceVersion(ctx context.Context, db queries.Querier) error {
	return db.SaveSourceVersion(ctx, queries.SaveSourceVersionParams{
		Asset:    s.parent.parent.value,
		Content:  s.parent.value,
		Cursor:   s.value,
		Origin:   s.parent.parent.parent.secondary,
		SourceID: s.parent.parent.parent.primary,
	})
}

func (s namedScope158) SetSourceMetadata(ctx context.Context, db queries.Querier) error {
	return db.SetSourceMetadata(ctx, queries.SetSourceMetadataParams{
		Config:     s.parent.parent.parent.value,
		ID:         s.parent.parent.parent.parent.secondary,
		Name:       s.parent.parent.value,
		SpaceID:    s.parent.parent.parent.parent.primary,
		SyncCursor: s.parent.value,
		UpdatedAt:  s.value,
	})
}

func (s namedScope161) ShareMedia(ctx context.Context, db queries.Querier) error {
	return db.ShareMedia(ctx, queries.ShareMediaParams{
		AssetID:  s.parent.parent.value,
		Cursor:   s.parent.value,
		Digest:   s.parent.parent.parent.secondary,
		SourceID: s.value,
		SpaceID:  s.parent.parent.parent.primary,
	})
}

func (s namedScope164) StartRefreshRun(ctx context.Context, db queries.Querier) error {
	return db.StartRefreshRun(ctx, queries.StartRefreshRunParams{
		ID:        s.parent.parent.parent.secondary,
		Phase:     s.parent.parent.value,
		SpaceID:   s.parent.parent.parent.primary,
		StartedAt: s.parent.value,
		State:     s.value,
	})
}

func (s namedScope169) StoreFile(ctx context.Context, db queries.Querier) error {
	return db.StoreFile(ctx, queries.StoreFileParams{
		Cursor:   s.parent.parent.parent.parent.value,
		Digest:   s.parent.parent.parent.parent.parent.secondary,
		Filename: s.parent.parent.parent.value,
		MimeType: s.parent.parent.value,
		Parser:   s.parent.value,
		SourceID: s.value,
		SpaceID:  s.parent.parent.parent.parent.parent.primary,
	})
}

func (s namedScope173) TrackInboundEdit(ctx context.Context, db queries.Querier) error {
	return db.TrackInboundEdit(ctx, queries.TrackInboundEditParams{
		ConsumerSchema: s.parent.parent.parent.value,
		OwnerID:        s.parent.parent.value,
		SlotID:         s.parent.value,
		SlotKind:       s.value,
		SourceSchema:   s.parent.parent.parent.parent.secondary,
		SpaceID:        s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope175) UpdateLibraryItem(ctx context.Context, db queries.Querier) error {
	return db.UpdateLibraryItem(ctx, queries.UpdateLibraryItemParams{
		ID:      s.parent.parent.secondary,
		Parent:  s.parent.value,
		SpaceID: s.parent.parent.primary,
		Title:   s.value,
	})
}

func (s namedScope177) UpsertPresence(ctx context.Context, db queries.Querier) error {
	return db.UpsertPresence(ctx, queries.UpsertPresenceParams{
		Author: s.parent.value,
		Client: s.parent.parent.secondary,
		Focus:  s.value,
		ItemID: s.parent.parent.primary,
	})
}

func (s namedScope178) UpsertPublication(ctx context.Context, db queries.Querier) error {
	return db.UpsertPublication(ctx, queries.UpsertPublicationParams{
		Cursor:        s.parent.parent.parent.value,
		PageID:        s.parent.parent.value,
		PageVersion:   s.parent.value,
		SchemaID:      s.parent.parent.parent.parent.secondary,
		SchemaVersion: s.value,
		SourceID:      s.parent.parent.parent.parent.primary,
	})
}

func (s namedScope161) VerifyMedia(ctx context.Context, db queries.Querier) (int64, error) {
	return db.VerifyMedia(ctx, queries.VerifyMediaParams{
		AssetID:  s.parent.parent.value,
		Cursor:   s.parent.value,
		Digest:   s.parent.parent.parent.secondary,
		SourceID: s.value,
		SpaceID:  s.parent.parent.parent.primary,
	})
}

func (s namedScope183) WriteReview(ctx context.Context, db queries.Querier) error {
	return db.WriteReview(ctx, queries.WriteReviewParams{
		Author:      s.parent.parent.parent.parent.value,
		Decision:    s.parent.parent.parent.value,
		EntryID:     s.parent.parent.value,
		Fingerprint: s.parent.value,
		PageKey:     s.parent.parent.parent.parent.parent.secondary,
		Reason:      s.value,
		SpaceID:     s.parent.parent.parent.parent.parent.primary,
	})
}
