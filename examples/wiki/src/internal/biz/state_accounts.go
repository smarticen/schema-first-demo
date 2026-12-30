package biz

import (
	"context"
	"database/sql"
	"errors"

	kerrors "github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/api/space/v1/rbac"
	gen "example.com/wiki/internal/biz"
)

func (data *State) Register(ctx context.Context, user Account, hash string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		result, err := data.Execute(ctx, gen.QueryStmtRegister, user.Email, user.Name, hash)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return kerrors.Conflict("EXISTS", "邮箱已注册")
		}
		return data.welcome(ctx, user.Email)
	})
}
func (data *State) Credentials(ctx context.Context, email string) (Account, string, error) {
	var user Account
	var hash string
	err := data.One(ctx, gen.QueryStmtCredentials, email).Scan(&user.Email, &user.Name, &hash)
	return user, hash, err
}
func (data *State) StartSession(ctx context.Context, email, digest string) error {
	return data.Write(ctx, gen.QueryStmtStartSession, digest, email)
}
func (data *State) Session(ctx context.Context, digest string) (Account, error) {
	var user Account
	err := data.One(ctx, gen.QueryStmtSession, digest).Scan(&user.Email, &user.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return user, LoginRequired()
	}
	return user, err
}
func (data *State) EndSession(ctx context.Context, digest string) error {
	return data.Write(ctx, gen.QueryStmtEndSession, digest)
}
func (data *State) ReplaceSecret(ctx context.Context, email, current, next string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		if err := data.modifyOne(ctx, gen.QueryStmtReplaceSecret, next, email, current); err != nil {
			return err
		}
		if err := data.Write(ctx, gen.QueryStmtReplaceSecret2, email); err != nil {
			return err
		}
		return data.Write(ctx, gen.QueryStmtReplaceSecret3, email)
	})
}
func (data *State) Role(ctx context.Context, space, email string) (string, error) {
	var role string
	err := data.One(ctx, gen.QueryStmtRole, space, email).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Denied()
	}
	return role, err
}
func (data *State) Scope(ctx context.Context, kind, id string) (string, error) {
	queries := map[string]gen.Statement{"source": gen.QueryStmtScope, "meta_schema": gen.QueryStmtScope2, "wiki_page": gen.QueryStmtScope3, "run": gen.QueryStmtScope4}
	query, ok := queries[kind]
	if !ok {
		return "", Denied()
	}
	var space string
	err := data.One(ctx, query, id).Scan(&space)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Denied()
	}
	return space, err
}
func (data *State) Roster(ctx context.Context, space string) ([]Member, error) {
	rows, err := data.Many(ctx, gen.QueryStmtRoster, space, space)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var members []Member
	for rows.Next() {
		var member Member
		if err = rows.Scan(&member.Email, &member.Name, &member.Role, &member.Invitation); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}
func (data *State) modifyOne(ctx context.Context, query gen.Statement, args ...any) error {
	result, err := data.Execute(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if count != 1 {
		return Denied()
	}
	return err
}
func (data *State) Manage(ctx context.Context, space, actor, action string, member Member) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		if action == "create" {
			return data.Write(ctx, gen.QueryStmtManage, space, actor)
		}
		role, err := data.Role(ctx, space, actor)
		if err != nil {
			return err
		}
		if !rbac.HasPermission(role, "space:write") {
			return Denied()
		}
		if action == "cancel" {
			return data.modifyOne(ctx, gen.QueryStmtManage2, space, member.Invitation, role, actor)
		}
		if role != "owner" || member.Email == actor {
			return Denied()
		}
		return data.amend(ctx, space, actor, action, member)
	})
}
func (data *State) mayDemote(ctx context.Context, space, email string) error {
	var personal bool
	var owners int64
	if err := data.One(ctx, gen.QueryPersonalOwner, space, email).Scan(&personal); err != nil {
		return err
	}
	if err := data.One(ctx, gen.QueryOwnerCount, space).Scan(&owners); err != nil {
		return err
	}
	if personal || owners <= 1 {
		return invalid("须保留个人空间本人及至少一位创建者")
	}
	return nil
}

func (data *State) amend(ctx context.Context, space, actor, action string, member Member) error {
	target, err := data.Role(ctx, space, member.Email)
	if err != nil {
		return err
	}
	if target == "owner" {
		if err = data.mayDemote(ctx, space, member.Email); err != nil {
			return err
		}
	}
	switch action {
	case "remove":
		return data.modifyOne(ctx, gen.QueryStmtAmend, space, member.Email)
	case "transfer":
		if err := teamSpace(ctx, data, space); err != nil {
			return err
		}
		if err := data.modifyOne(ctx, gen.QueryStmtAmend3, "owner", space, member.Email); err != nil {
			return err
		}
		return data.modifyOne(ctx, gen.QueryStmtAmend2, space, actor)
	case "role":
		if ValidRole(member.Role) {
			return data.modifyOne(ctx, gen.QueryStmtAmend3, member.Role, space, member.Email)
		}
	}
	return Denied()
}
