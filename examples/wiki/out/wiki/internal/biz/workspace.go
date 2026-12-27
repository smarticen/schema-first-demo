package biz

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"net/mail"
	"strings"
	"sync"
	"time"
)

type Run struct {
	ID, Space, Phase, State, Reason string
	Changed, Failed                 int32
	Started, Finished               time.Time
}
type Snapshot struct{ ID, Cursor, Content, Origin, Product, Asset string }
type Publication struct {
	ID, Cursor, Schema     string
	Version, SchemaVersion int64
}
type Store interface {
	AccountStore
	LibraryStore
	Transaction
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
	retrieval    *RetrievalUsecase
	store        Store
	spaces       *SpaceUsecase
	sources      *SourceUsecase
	pages        *WikiPageUsecase
	schemas      *MetaSchemaUsecase
	compiler     *CompilerUsecase
	audit        *AuditUsecase
	auditWriter  *ActorRuntime[struct{}, auditRequest]
	compilations *PipelineStage[refreshJob, refreshResult]
	mu           sync.Mutex
	active       map[string]string
}

func NewWorkspace(store Store, spaces *SpaceUsecase, sources *SourceUsecase, pages *WikiPageUsecase, schemas *MetaSchemaUsecase, compiler *CompilerUsecase, audit *AuditUsecase) *Workspace {
	return &Workspace{store: store, spaces: spaces, sources: sources, pages: pages, schemas: schemas, compiler: compiler, audit: audit, active: make(map[string]string)}
}
func invalid(message string) error { return errors.BadRequest("INVALID_INPUT", message) }
func digest(text string) string    { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
func (work *Workspace) check(ctx context.Context, space string) error {
	id, err := uuid.Parse(space)
	if err != nil {
		return ErrSpaceInvalidArgument
	}
	_, err = work.spaces.GetSpace(ctx, id)
	return err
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
	return id, token, work.store.Invite(ctx, id, space, strings.ToLower(address.Address), role, digest(token))
}
func (work *Workspace) Accept(ctx context.Context, token string) (string, string, error) {
	return work.store.Accept(ctx, digest(strings.TrimSpace(token)))
}
func (work *Workspace) Issue(ctx context.Context, space, label string, scopes []string) (string, string, error) {
	if err := work.check(ctx, space); err != nil {
		return "", "", err
	}
	if len(scopes) == 0 || strings.TrimSpace(label) == "" {
		return "", "", invalid("请输入名称并选择只读权限")
	}
	for _, scope := range scopes {
		if scope != "wiki:read" && scope != "retrieval:read" {
			return "", "", invalid("仅允许只读权限")
		}
	}
	id, token := uuid.NewString(), "wiki_"+rand.Text()
	return id, token, work.store.Issue(ctx, id, space, label, strings.Join(scopes, ","), digest(token))
}
func (work *Workspace) Authorize(ctx context.Context, token, space, scope string) error {
	return work.store.Authorize(ctx, digest(token), space, scope)
}
func (audit *AuditUsecase) RecordAudit(ctx context.Context, store Store, space, actor, action, target string) error {
	return store.Log(ctx, space, actor, action, target)
}
func (work *Workspace) Spaces(ctx context.Context) ([]*Space, error) {
	return work.spaces.ListSpaces(ctx, ListLimit(100000))
}
