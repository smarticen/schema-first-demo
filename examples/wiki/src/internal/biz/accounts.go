package biz

import (
	"context"
	"crypto/rand"
	"net/mail"
	"strings"

	"github.com/go-kratos/kratos/v3/errors"
	"golang.org/x/crypto/bcrypt"

	gen "example.com/wiki/internal/biz"
)

type Account struct{ Email, Name string }

// The account primary key is the canonical login address. A display name
// can change or be shared. Background work has no personal identity.
func (a Account) principalID() string {
	if a.Email == "" {
		return ""
	}
	return "account/" + digest(a.Email)
}

type Member struct{ Email, Name, Role, Invitation string }
type AccountStore interface {
	MailStore
	Register(context.Context, Account, string) error
	Credentials(context.Context, string) (Account, string, error)
	StartSession(context.Context, string, string) error
	Session(context.Context, string) (Account, error)
	EndSession(context.Context, string) error
	ReplaceSecret(context.Context, string, string, string) error
	Role(context.Context, string, string) (string, error)
	Scope(context.Context, string, string) (string, error)
	Roster(context.Context, string) ([]Member, error)
	Manage(context.Context, string, string, string, Member) error
}
type identityKey struct{}

func WithUser(ctx context.Context, user Account) context.Context {
	return context.WithValue(gen.WithVisibleSpaces(ctx, user.Email), identityKey{}, user)
}
func User(ctx context.Context) Account { user, _ := ctx.Value(identityKey{}).(Account); return user }
func Denied() error                    { return errors.Forbidden("NO_ACCESS", "没有此空间的操作权限") }
func LoginRequired() error             { return errors.Unauthorized("SIGN_IN", "请先登录") }

// Account and internal service roles can never be assigned as memberships.
func ValidRole(role string) bool {
	return role == "owner" || role == "viewer" || role == "editor" || role == "admin"
}

const accountRole = "account"

func verifier(secret string) (string, error) {
	if len(secret) < 8 || len(secret) > 72 {
		return "", invalid("密码长度应为 8 至 72 字节")
	}
	encoded, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	return string(encoded), err
}
func (work *Workspace) Signup(ctx context.Context, email, name, secret string) (Account, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || name == "" || len(name) > 100 {
		return Account{}, "", invalid("请填写有效邮箱和姓名")
	}
	hash, err := verifier(secret)
	if err != nil {
		return Account{}, "", err
	}
	user := Account{Email: email, Name: name}
	if err := work.store.Register(ctx, user, hash); err != nil {
		return Account{}, "", err
	}
	return work.start(ctx, user)
}
func (work *Workspace) Login(ctx context.Context, email, secret string) (Account, string, error) {
	user, hash, err := work.store.Credentials(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret)) != nil {
		return Account{}, "", errors.Unauthorized("LOGIN_FAILED", "邮箱或密码错误")
	}
	return work.start(ctx, user)
}
func (work *Workspace) start(ctx context.Context, user Account) (Account, string, error) {
	token := rand.Text()
	return user, token, work.store.StartSession(ctx, user.Email, digest(token))
}
func (work *Workspace) Session(ctx context.Context, token string) (Account, error) {
	if token == "" {
		return Account{}, LoginRequired()
	}
	return work.store.Session(ctx, digest(token))
}
func (work *Workspace) Logout(ctx context.Context, token string) error {
	return work.store.EndSession(ctx, digest(token))
}
func (work *Workspace) Change(ctx context.Context, secret, replacement string) error {
	user, current, err := work.store.Credentials(ctx, User(ctx).Email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(current), []byte(secret)) != nil {
		return invalid("原密码错误")
	}
	hash, err := verifier(replacement)
	if err != nil {
		return err
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.activeAccount(ctx); err != nil {
			return err
		}
		return work.store.ReplaceSecret(ctx, user.Email, current, hash)
	})
}
func (work *Workspace) Role(ctx context.Context, space string) (string, error) {
	return work.store.Role(ctx, space, User(ctx).Email)
}
func (work *Workspace) Scope(ctx context.Context, kind, id string) (string, error) {
	return work.store.Scope(ctx, kind, id)
}
func (work *Workspace) Roster(ctx context.Context, space string) ([]Member, error) {
	return work.store.Roster(ctx, space)
}
func (work *Workspace) Manage(ctx context.Context, space, action string, member Member) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if action == "create" {
			if err := work.activeAccount(ctx); err != nil {
				return err
			}
		} else if err := work.recheck(ctx, space); err != nil {
			return err
		}
		return work.store.Manage(ctx, space, User(ctx).Email, action, member)
	})
}
