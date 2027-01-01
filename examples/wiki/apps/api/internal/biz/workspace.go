package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/realtime"
	"example.com/wiki/internal/wikirules"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

type Run struct {
	ID, Space, Phase, State, Reason          string
	Changed, Failed, Withdrawn, Publications int32
	Sources                                  []SourceProgress
	Started, Finished                        time.Time
}
type Snapshot struct {
	Route                                     string
	Selection                                 []string
	Media                                     []mediaObject
	Locations                                 []string
	Space, ID, Cursor, Content, Origin, Asset string
	Name, SourceType, Latest                  string
	Attributes                                map[string]string
}
type Publication struct {
	ID, Cursor, Schema     string
	Version, SchemaVersion int64
}
type Store interface {
	AccountStore
	LibraryStore
	domain.Statements
	Invite(context.Context, string, string, string, string, string) error
	Accept(context.Context, string) (string, string, error)
	Issue(context.Context, string, string, string, string, string) error
	Authorize(context.Context, string, string, string) error
	Log(context.Context, string, string, string, string) error
	Save(context.Context, Snapshot) error
	Read(context.Context, string, string, string) (Snapshot, error)
	Published(context.Context, string) (Publication, error)
	Publish(context.Context, string, Publication) error
	Uses(context.Context, string) ([]string, error)
	Record(context.Context, Run, []string) error
	History(context.Context, string, int) ([]Run, error)
	Failures(context.Context, string) (string, []string, error)
}
type Workspace struct {
	domain.TransactionEffects
	indexer      *indexWorker
	store        Store
	readerLists  domain.ReaderLists
	spaces       domain.SpaceActions
	sources      domain.SourceActions
	pages        domain.WikiPageActions
	schemas      domain.MetaSchemaActions
	compiler     domain.CompilerEffects
	compilations *domain.PipelineStage[refreshJob, refreshResult]
	mu           sync.Mutex
	active       map[string]*refreshLease
	live         *realtime.Handler
	pulling      sync.Map
}

// Build wires only the application-specific behavior. Standard operations
// continue to use the use cases and transaction-aware repositories.
func Build(d domain.Dependencies) domain.Application {
	work := &Workspace{

		readerLists: d.ReaderLists,
		spaces:      d.Space,
		sources:     d.Source,
		pages:       d.WikiPage,
		schemas:     d.MetaSchema,
		active:      make(map[string]*refreshLease),
	}
	work.store = &State{Statements: d.Statements, afterChange: work.invalidateCopies}
	work.TransactionEffects = domain.BindTransactionEffects(work.store, work)
	work.live = realtime.New(domain.CollaborationPrefix, domain.SessionCookieName, work.store)
	return work
}

func invalid(message string) error { return errors.BadRequest("INVALID_INPUT", message) }
func digest(text string) string    { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func digestJSON(value any) string { return digest(definitionText(value)) }

// Check access on the transaction snapshot used by the protected operation.
// Refresh admission and publication start each require a fresh check.
func (work *Workspace) withSpaceGrant(ctx context.Context, space string, action func(context.Context) error) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.check(ctx, space); err != nil {
			return err
		}
		return action(ctx)
	})
}

func (work *Workspace) check(ctx context.Context, space string) error {
	id, err := uuid.Parse(space)
	if err != nil {
		return domain.ErrSpaceInvalidArgument
	}
	if _, err = work.spaces.GetSpace(ctx, id); err != nil {
		return err
	}
	return work.recheck(ctx, space)
}
func (work *Workspace) Invite(ctx context.Context, space, email, role string) (string, string, error) {
	if err := work.check(ctx, space); err != nil {
		return "", "", err
	}
	address, err := mail.ParseAddress(email)
	if err != nil || !ValidRole(role) {
		return "", "", invalid("请填写有效邮箱并选择成员角色")
	}
	id, token := uuid.NewString(), rand.Text()
	err = work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.recheck(ctx, space); err != nil {
			return err
		}
		return work.store.Invite(ctx, id, space, strings.ToLower(address.Address), role, digest(token))
	})
	return id, token, err
}
func (work *Workspace) Accept(ctx context.Context, token string) (string, string, error) {
	return work.acceptDigest(ctx, digest(strings.TrimSpace(token)))
}
func (work *Workspace) Issue(ctx context.Context, space, label string, scopes []string) (string, string, error) {
	if err := work.check(ctx, space); err != nil {
		return "", "", err
	}
	if len(scopes) == 0 || strings.TrimSpace(label) == "" {
		return "", "", invalid("请输入名称并选择只读权限")
	}
	if !lo.EveryBy(scopes, func(scope string) bool { return wikirules.ScopeKind(scope) == "read" }) {
		return "", "", invalid("仅允许只读权限")
	}
	return work.issueToken(ctx, space, label, scopes, "")
}
func (work *Workspace) Authorize(ctx context.Context, token, space, scope string) error {
	return work.store.Authorize(ctx, digest(token), space, scope)
}
func (work *Workspace) Spaces(ctx context.Context) ([]*domain.Space, error) {
	return work.spaces.ListSpaces(ctx, aipquery.ListLimit(100000))
}
