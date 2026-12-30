package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

type State struct {
	gen.Statements
	afterChange func(context.Context, Snapshot) error
}

func NewState(port gen.Statements) Store { return &State{Statements: port} }
func (data *State) Log(ctx context.Context, space, actor, action, target string) error {
	return data.Q(ctx).RecordAuditEvent(ctx, queries.RecordAuditEventParams{
		SpaceID:  space,
		Actor:    actor,
		Action:   action,
		TargetID: target,
	})
}
func (data *State) Invite(ctx context.Context, id, space, email, role, digest string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		actor := User(ctx).Email
		creator, err := data.Role(ctx, space, actor)
		if err != nil || !ValidRole(role) || (creator != "owner" && (creator != "admin" || role != "viewer")) {
			return Denied()
		}

		_, err = ops.Email(email).GetMemberRole(ctx, data.Q(ctx), space)

		if err == nil {
			return invalid("对方已经加入空间，请在成员列表管理权限")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := ops.SpaceID(space).ExpireInvitations(ctx, data.Q(ctx), email); err != nil {
			return err
		}
		return data.Q(ctx).CreateInvitation(ctx, queries.CreateInvitationParams{
			ID:        id,
			SpaceID:   space,
			Email:     email,
			Role:      role,
			Digest:    digest,
			Expires:   time.Now().Add(24 * time.Hour).Unix(),
			InvitedBy: actor,
		})
	})
}
func (data *State) Accept(ctx context.Context, digest string) (string, string, error) {
	var space, role, email string
	err := data.InTx(ctx, func(ctx context.Context) error {
		acceptedInviteRow, err := ops.Email(User(ctx).Email).AcceptedInvite(ctx, data.Q(ctx), digest)
		if err == nil {
			space, role = acceptedInviteRow.SpaceID, acceptedInviteRow.Role
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		acceptInvitationRow, err := ops.Email(User(ctx).Email).AcceptInvitation(ctx, data.Q(ctx), digest)
		if err == nil {
			space, role, email = acceptInvitationRow.SpaceID, acceptInvitationRow.Role, acceptInvitationRow.Email
		}
		if errors.Is(err, sql.ErrNoRows) {
			return kerrors.BadRequest("INVALID_INVITE", "邀请已使用或失效")
		}
		if err != nil {
			return err
		}
		if !ValidRole(role) {
			return Denied()
		}
		if err := modifyOne(ops.SpaceID(space).Email(email).AddInvitedMember(ctx, data.Q(ctx), role)); err != nil {
			return err
		}
		return modifyOne(ops.Email(email).AcceptReceipt(ctx, data.Q(ctx), digest))
	})
	return space, role, err
}
func (data *State) Issue(ctx context.Context, id, space, label, scopes, digest string) error {
	return data.Q(ctx).IssueAgentToken(ctx, queries.IssueAgentTokenParams{
		ID:      id,
		SpaceID: space,
		Label:   label,
		Scopes:  scopes,
		Digest:  digest,
		Expires: time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
}
func (data *State) Authorize(ctx context.Context, digest, space, scope string) error {
	_, err := stringOr(kerrors.Forbidden("DENIED", "凭证无效或权限不足"))(ops.Digest(digest).ID(space).GetAuthorizedAgent(ctx, data.Q(ctx), textParam(scope)))
	return err
}
func (s *Snapshot) createSource(ctx context.Context, db queries.Querier, config, now string) error {
	return db.InsertLibrarySource(ctx, queries.InsertLibrarySourceParams{
		ID:         s.ID,
		SpaceID:    s.Space,
		Name:       s.Name,
		SourceType: s.SourceType,
		Config:     config,
		SyncCursor: s.Cursor,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
}

func (s *Snapshot) updateSource(ctx context.Context, db queries.Querier, config, now string) error {
	return db.SetSourceMetadata(ctx, queries.SetSourceMetadataParams{
		Config:     config,
		SyncCursor: s.Cursor,
		UpdatedAt:  now,
		Name:       s.Name,
		SpaceID:    s.Space,
		ID:         s.ID,
	})
}

func (data *State) Save(ctx context.Context, snap Snapshot) error {
	if err := data.Q(ctx).SaveSourceVersion(ctx, queries.SaveSourceVersionParams{
		SourceID: snap.ID,
		Cursor:   snap.Cursor,
		Content:  snap.Content,
		Origin:   snap.Origin,
		Asset:    snap.Asset,
	}); err != nil {
		return err
	}
	if snap.Attributes == nil {
		snap.Attributes = map[string]string{}
	}
	if snap.Attributes["@basis"] != "" {
		if _, err := snap.routes(); err != nil {
			snap.Attributes["@recheck"] = "true"
		}
	}
	if err := data.Q(ctx).SaveMetadata(ctx, queries.SaveMetadataParams{
		SourceID:   snap.ID,
		Cursor:     snap.Cursor,
		Name:       snap.Name,
		SourceType: snap.SourceType,
		Attributes: string(definitionJSON(snap.Attributes)),
	}); err != nil {
		return err
	}
	if err := data.confirmObservation(ctx, snap); err != nil {
		return err
	}
	if err := recordDeclarations(ctx, data, snap); err != nil {
		return err
	}
	return indexDraft(ctx, data, snap.Space, snap)
}
func (data *State) Read(ctx context.Context, space, id, version string) (Snapshot, error) {
	snap, err := data.readStoredRevision(ctx, space, id, version)
	if err == nil {
		err = data.checkCaseRegistry(ctx, snap)
	}
	if err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// Check the case registry before delivering any stored revision.
func (data *State) readStoredRevision(ctx context.Context, space, id, version string) (Snapshot, error) {
	snap := Snapshot{Space: space}
	revisionRow, err := ops.SpaceID(space).ID(id).Revision(ctx, data.Q(ctx), version)
	if err == nil {
		snap.ID = revisionRow.SourceID
		snap.Cursor = revisionRow.Cursor
		snap.Content = revisionRow.Content
		snap.Origin = revisionRow.Origin
		snap.Asset = revisionRow.Asset
		snap.Name = revisionRow.Name
		snap.SourceType = revisionRow.SourceType
		snap.Latest = revisionRow.SyncCursor
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = gen.ErrSourceNotFound
	}
	if err == nil {
		err = snap.loadMetadata(revisionRow.Attributes)
	}
	return snap, err
}

func (s *Snapshot) loadMetadata(raw string) error {
	s.Attributes = map[string]string{}
	if raw != "[]" {
		if err := json.Unmarshal([]byte(raw), &s.Attributes); err != nil {
			return err
		}
	}
	return s.unpack()
}

func (data *State) Published(ctx context.Context, id string) (Publication, error) {
	var pub Publication
	getPublicationRow, err := data.Q(ctx).GetPublication(ctx, id)
	if err == nil {
		pub.ID = getPublicationRow.PageID
		pub.Cursor = getPublicationRow.Cursor
		pub.Version = getPublicationRow.PageVersion
		pub.Schema = getPublicationRow.SchemaID
		pub.SchemaVersion = getPublicationRow.SchemaVersion
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return pub, err
}
func (data *State) Publish(ctx context.Context, id string, pub Publication) error {
	return data.Q(ctx).UpsertPublication(ctx, queries.UpsertPublicationParams{
		SourceID:      id,
		PageID:        pub.ID,
		Cursor:        pub.Cursor,
		PageVersion:   pub.Version,
		SchemaID:      pub.Schema,
		SchemaVersion: pub.SchemaVersion,
	})
}
func (data *State) Uses(ctx context.Context, id string) ([]string, error) {
	return data.Q(ctx).ListPagesUsingSchema(ctx, id)
}

func (data *State) Record(ctx context.Context, run Run, failed []string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		if run.State == "running" {
			return data.Q(ctx).StartRefreshRun(ctx, queries.StartRefreshRunParams{
				ID:        run.ID,
				SpaceID:   run.Space,
				Phase:     run.Phase,
				State:     run.State,
				StartedAt: run.Started.UTC().Format(runClock),
			})
		}
		err := updateOneRun(data.Q(ctx).FinishRefreshRun(ctx, queries.FinishRefreshRunParams{
			Phase:        run.Phase,
			State:        run.State,
			FailedCount:  int64(len(failed)),
			ErrorSummary: run.Reason,
			FinishedAt:   run.Finished.UTC().Format(runClock),
			ID:           run.ID,
			SpaceID:      run.Space,
		}))
		if err != nil {
			return err
		}
		for _, id := range failed {
			if err := ops.SourceID(id).RecordRefreshFailure(ctx, data.Q(ctx), run.ID); err != nil {
				return err
			}
		}
		return nil
	})
}
func (data *State) History(ctx context.Context, space string, limit int) ([]Run, error) {
	return scanList(readRows(ops.SpaceID(space).ListRefreshRuns(ctx, data.Q(ctx), int64(limit))), func(record queries.RefreshRun) (Run, error) {
		var run Run
		run.ID = record.ID
		run.Space = record.SpaceID
		run.Phase = record.Phase
		run.State = record.State
		run.Changed = int32(record.ChangedCount)
		run.Failed = int32(record.FailedCount)
		run.Reason = record.ErrorSummary
		run.Withdrawn = int32(record.WithdrawnCount)
		run.Publications = int32(record.PublicationCount)
		if err := json.Unmarshal([]byte(record.SourceResults), &run.Sources); err != nil {
			return run, err
		}
		run.Started, _ = time.Parse(time.RFC3339Nano, record.StartedAt)
		run.Finished, _ = time.Parse(time.RFC3339Nano, record.FinishedAt)
		return run, nil
	}, false)
}
func (data *State) Failures(ctx context.Context, id string) (string, []string, error) {
	space, err := stringOr(kerrors.NotFound("RUN_NOT_FOUND", "刷新记录不存在"))(data.Q(ctx).GetRunSpace(ctx, id))
	if err != nil {
		return "", nil, err
	}
	ids, err := data.Q(ctx).ListFailedSources(ctx, id)
	return space, ids, err
}
