package biz

import (
	"context"
	"database/sql"
	"errors"

	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/api/space/v1/rbac"
)

func (data *State) Register(ctx context.Context, user Account, hash string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		count, err := ops.Email(user.Email).Name(user.Name).RegisterAccount(ctx, data.Q(ctx), hash)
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
	row, err := data.Q(ctx).GetCredentials(ctx, email)
	if err != nil {
		return Account{}, "", err
	}
	return Account{Email: row.Email, Name: row.Name}, row.Verifier, nil
}
func (data *State) StartSession(ctx context.Context, email, digest string) error {
	return ops.Email(email).CreateSession(ctx, data.Q(ctx), digest)
}
func (data *State) Session(ctx context.Context, digest string) (Account, error) {
	row, err := data.Q(ctx).GetSessionAccount(ctx, digest)
	if errors.Is(err, sql.ErrNoRows) {
		err = LoginRequired()
	}
	return discardOnError(Account(row), err)
}
func (data *State) EndSession(ctx context.Context, digest string) error {
	return data.Q(ctx).EndSession(ctx, digest)
}
func (data *State) ReplaceSecret(ctx context.Context, email, current, next string) error {
	return data.InTx(ctx, func(ctx context.Context) error {
		if err := modifyOne(data.Q(ctx).ChangeVerifier(ctx, queries.ChangeVerifierParams{
			Verifier:        next,
			Email:           email,
			CurrentVerifier: current,
		})); err != nil {
			return err
		}
		return resetSessions(ctx, data.Q(ctx), email)
	})
}

func resetSessions(ctx context.Context, q queries.Querier, email string) error {
	if err := q.ClearEmailActions(ctx, email); err != nil {
		return err
	}
	return q.RevokeSessions(ctx, email)
}

func (data *State) Role(ctx context.Context, space, email string) (string, error) {
	return stringOr(Denied())(ops.Email(email).GetMemberRole(ctx, data.Q(ctx), space))
}
func (data *State) Scope(ctx context.Context, kind, id string) (string, error) {
	q := data.Q(ctx)
	switch kind {
	case "source":
		return stringOr(Denied())(q.GetSourceSpace(ctx, id))
	case "meta_schema":
		return stringOr(Denied())(q.GetSchemaSpace(ctx, id))
	case "wiki_page":
		return stringOr(Denied())(q.GetPageSpace(ctx, id))
	case "run":
		return stringOr(Denied())(q.GetRunSpace(ctx, id))
	default:
		return "", Denied()
	}
}
func modifyOne(result sql.Result, err error) error {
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
			return ops.SpaceID(space).AddSpaceOwner(ctx, data.Q(ctx), actor)
		}
		role, err := data.Role(ctx, space, actor)
		if err != nil {
			return err
		}
		if !rbac.HasPermission(role, "space:write") {
			return Denied()
		}
		if action == "cancel" {
			return modifyOne(ops.SpaceID(space).ID(member.Invitation).
				ActorRole(role).InvitedBy(actor).CancelInvitation(ctx, data.Q(ctx)))
		}
		if role != "owner" || member.Email == actor {
			return Denied()
		}
		return data.amend(ctx, space, actor, action, member)
	})
}
func (data *State) mayDemote(ctx context.Context, space, email string) error {
	personal, err := ops.SpaceID(space).PersonalOwner(ctx, data.Q(ctx), email)
	if err != nil {
		return err
	}
	owners, err := data.Q(ctx).OwnerCount(ctx, space)
	if err == nil && (personal || owners <= 1) {
		return invalid("须保留个人空间本人及至少一位创建者")
	}
	return err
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
		return modifyOne(ops.SpaceID(space).RemoveMember(ctx, data.Q(ctx), member.Email))
	case "transfer":
		if err := teamSpace(ctx, data, space); err != nil {
			return err
		}
		if err := modifyOne(ops.SpaceID(space).Email(member.Email).SetMemberRole(ctx, data.Q(ctx), "owner")); err != nil {
			return err
		}
		return modifyOne(ops.SpaceID(space).DemoteOwner(ctx, data.Q(ctx), actor))
	case "role":
		if ValidRole(member.Role) {
			return modifyOne(ops.SpaceID(space).Email(member.Email).SetMemberRole(ctx, data.Q(ctx), member.Role))
		}
	}
	return Denied()
}
