package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	kerrors "github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
)

type State struct {
	gen.Statements
	afterChange func(context.Context, Snapshot) error
}

func NewState(port gen.Statements) Store { return &State{Statements: port} }
func (data *State) Log(ctx context.Context, space, actor, action, target string) error {
	return data.Write(ctx, gen.QueryStmtLog, space, actor, action, target)
}
func (data *State) Invite(ctx context.Context, id, space, email, role, digest string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		actor := User(ctx).Email
		creator, err := data.Role(ctx, space, actor)
		if err != nil || !ValidRole(role) || (creator != "owner" && (creator != "admin" || role != "viewer")) {
			return Denied()
		}
		var current string
		err = data.One(ctx, gen.QueryStmtRole, space, email).Scan(&current)
		if err == nil {
			return invalid("对方已经加入空间，请在成员列表管理权限")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := data.Write(ctx, gen.QueryStmtInvite, space, email); err != nil {
			return err
		}
		return data.Write(ctx, gen.QueryStmtInvite2, id, space, email, role, digest, time.Now().Add(24*time.Hour).Unix(), actor)
	})
}
func (data *State) Accept(ctx context.Context, digest string) (string, string, error) {
	var space, role, email string
	err := data.InTx(ctx, func(ctx context.Context) error {
		err := data.One(ctx, gen.QueryAcceptedInvite, digest, User(ctx).Email).Scan(&space, &role)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		err = data.One(ctx, gen.QueryStmtAccept, digest, User(ctx).Email).Scan(&space, &role, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return kerrors.BadRequest("INVALID_INVITE", "邀请已使用或失效")
		}
		if err != nil {
			return err
		}
		if !ValidRole(role) {
			return Denied()
		}
		if err := data.modifyOne(ctx, gen.QueryStmtAccept2, space, email, role); err != nil {
			return err
		}
		return data.modifyOne(ctx, gen.QueryAcceptReceipt, digest, email)
	})
	return space, role, err
}
func (data *State) Issue(ctx context.Context, id, space, label, scopes, digest string) error {
	return data.Write(ctx, gen.QueryStmtIssue, id, space, label, scopes, digest, time.Now().Add(30*24*time.Hour).Unix())
}
func (data *State) Authorize(ctx context.Context, digest, space, scope string) error {
	var id string
	err := data.One(ctx, gen.QueryStmtAuthorize, digest, space, scope).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return kerrors.Forbidden("DENIED", "凭证无效或权限不足")
	}
	return err
}
func (data *State) Save(ctx context.Context, snap Snapshot) error {
	if err := data.Write(ctx, gen.QueryStmtSave, snap.ID, snap.Cursor, snap.Content, snap.Origin, snap.Asset); err != nil {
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
	if err := data.Write(ctx, gen.QuerySaveMetadata, snap.ID, snap.Cursor, snap.Name, snap.SourceType, string(definitionJSON(snap.Attributes))); err != nil {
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
	var metadata string
	err := data.One(ctx, gen.QueryRevision, space, id, version).Scan(&snap.ID, &snap.Cursor, &snap.Content, &snap.Origin, &snap.Asset, &snap.Name, &snap.SourceType, &metadata, &snap.Latest)
	if errors.Is(err, sql.ErrNoRows) {
		err = gen.ErrSourceNotFound
	}
	if err == nil {
		err = snap.loadMetadata(metadata)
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
	err := data.One(ctx, gen.QueryStmtPublished, id).Scan(&pub.ID, &pub.Cursor, &pub.Version, &pub.Schema, &pub.SchemaVersion)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return pub, err
}
func (data *State) Publish(ctx context.Context, id string, pub Publication) error {
	return data.Write(ctx, gen.QueryStmtPublish, id, pub.ID, pub.Cursor, pub.Version, pub.Schema, pub.SchemaVersion)
}
func (data *State) Uses(ctx context.Context, id string) ([]string, error) {
	return data.keys(ctx, gen.QueryStmtUses, id)
}
func (data *State) keys(ctx context.Context, query gen.Statement, id string) ([]string, error) {
	rows, err := data.Many(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}
func (data *State) Record(ctx context.Context, run Run, failed []string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		if run.State == "running" {
			return data.Write(ctx, gen.QueryStmtStartRun, run.ID, run.Space, run.Phase, run.State, run.Started.UTC().Format(runClock))
		}
		err := updateOneRun(ctx, data, gen.QueryStmtRecord, run.Phase, run.State, len(failed), run.Reason,
			run.Finished.UTC().Format(runClock), run.ID, run.Space)
		if err != nil {
			return err
		}
		for _, id := range failed {
			if err := data.Write(ctx, gen.QueryStmtRecord2, run.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
func (data *State) History(ctx context.Context, space string, limit int) ([]Run, error) {
	rows, err := data.Many(ctx, gen.QueryStmtHistory, space, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []Run
	for rows.Next() {
		var run Run
		var start, end, results string
		if err := rows.Scan(&run.ID, &run.Space, &run.Phase, &run.State, &run.Changed, &run.Failed, &run.Reason, &start, &end, &run.Withdrawn, &run.Publications, &results); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(results), &run.Sources); err != nil {
			return nil, err
		}
		run.Started, _ = time.Parse(time.RFC3339Nano, start)
		run.Finished, _ = time.Parse(time.RFC3339Nano, end)
		runs = append(runs, run)
	}
	return runs, rows.Err()
}
func (data *State) Failures(ctx context.Context, id string) (string, []string, error) {
	var space string
	err := data.One(ctx, gen.QueryStmtFailures, id).Scan(&space)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, kerrors.NotFound("RUN_NOT_FOUND", "刷新记录不存在")
	}
	if err != nil {
		return "", nil, err
	}
	ids, err := data.keys(ctx, gen.QueryStmtFailures2, id)
	return space, ids, err
}
