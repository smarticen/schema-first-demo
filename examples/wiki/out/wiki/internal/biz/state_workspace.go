package biz

import (
	"context"
	"database/sql"
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"
	"time"
)

type State struct{ Statements }

func NewState(port Statements) Store { return &State{port} }
func (data *State) Log(ctx context.Context, space, actor, action, target string) error {
	return data.Write(ctx, QueryStmtLog, space, actor, action, target)
}
func (data *State) Invite(ctx context.Context, id, space, email, role, digest string) error {
	if err := data.Write(ctx, QueryStmtInvite, space, email); err != nil {
		return err
	}
	return data.Write(ctx, QueryStmtInvite2, id, space, email, role, digest, time.Now().Add(24*time.Hour).Unix())
}
func (data *State) Accept(ctx context.Context, digest string) (string, string, error) {
	var space, role, email string
	err := data.InTx(ctx, func(ctx context.Context) error {
		err := data.One(ctx, QueryStmtAccept, digest, User(ctx).Email).Scan(&space, &role, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return kerrors.BadRequest("INVALID_INVITE", "邀请已使用或失效")
		}
		if err != nil {
			return err
		}
		return data.Write(ctx, QueryStmtAccept2, space, email, role)
	})
	return space, role, err
}
func (data *State) Issue(ctx context.Context, id, space, label, scopes, digest string) error {
	return data.Write(ctx, QueryStmtIssue, id, space, label, scopes, digest, time.Now().Add(30*24*time.Hour).Unix())
}
func (data *State) Authorize(ctx context.Context, digest, space, scope string) error {
	var id string
	err := data.One(ctx, QueryStmtAuthorize, digest, space, scope).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return kerrors.Forbidden("DENIED", "凭证无效或权限不足")
	}
	return err
}
func (data *State) Save(ctx context.Context, snap Snapshot) error {
	return data.Write(ctx, QueryStmtSave, snap.ID, snap.Cursor, snap.Content, snap.Origin, snap.Product, snap.Asset)
}
func (data *State) Read(ctx context.Context, space, id, version string) (Snapshot, error) {
	var snap Snapshot
	err := data.One(ctx, QueryStmtRead, space, id, version).Scan(&snap.ID, &snap.Cursor, &snap.Content, &snap.Origin, &snap.Product, &snap.Asset)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSourceNotFound
	}
	return snap, err
}
func (data *State) Published(ctx context.Context, id string) (Publication, error) {
	var pub Publication
	err := data.One(ctx, QueryStmtPublished, id).Scan(&pub.ID, &pub.Cursor, &pub.Version, &pub.Schema, &pub.SchemaVersion)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return pub, err
}
func (data *State) Publish(ctx context.Context, id string, pub Publication) error {
	return data.Write(ctx, QueryStmtPublish, id, pub.ID, pub.Cursor, pub.Version, pub.Schema, pub.SchemaVersion)
}
func (data *State) Uses(ctx context.Context, id string) ([]string, error) {
	return data.keys(ctx, QueryStmtUses, id)
}
func (data *State) keys(ctx context.Context, query Statement, id string) ([]string, error) {
	rows, err := data.Many(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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
		err := data.Write(ctx, QueryStmtRecord, run.ID, run.Space, run.Phase, run.State, run.Changed, len(failed), run.Reason, run.Started.UTC().Format(time.RFC3339Nano), run.Finished.UTC().Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		for _, id := range failed {
			if err := data.Write(ctx, QueryStmtRecord2, run.ID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
func (data *State) History(ctx context.Context, space string, limit int) ([]Run, error) {
	rows, err := data.Many(ctx, QueryStmtHistory, space, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []Run
	for rows.Next() {
		var run Run
		var start, end string
		if err := rows.Scan(&run.ID, &run.Space, &run.Phase, &run.State, &run.Changed, &run.Failed, &run.Reason, &start, &end); err != nil {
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
	err := data.One(ctx, QueryStmtFailures, id).Scan(&space)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, kerrors.NotFound("RUN_NOT_FOUND", "刷新记录不存在")
	}
	if err != nil {
		return "", nil, err
	}
	ids, err := data.keys(ctx, QueryStmtFailures2, id)
	return space, ids, err
}
