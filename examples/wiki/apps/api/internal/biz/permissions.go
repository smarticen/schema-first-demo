package biz

import (
	"context"
	"slices"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	"example.com/wiki/api/space/v1/rbac"
	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/wikirules"
)

func field(message protoreflect.Message, name string) string {
	descriptor := message.Descriptor().Fields().ByName(protoreflect.Name(name))
	if descriptor == nil {
		return ""
	}
	return message.Get(descriptor).String()
}

func resolve(ctx context.Context, work *Workspace, op domain.RPCInfo, message protoreflect.Message) (string, error) {
	if op.Method == "RetryFailedItems" {
		return work.Scope(ctx, "run", field(message, "run_id"))
	}
	if op.CRUDRole == "create" || op.CRUDRole == "update" {
		resource := message.Descriptor().Fields().ByName(protoreflect.Name(op.Resource))
		if resource == nil || !message.Has(resource) {
			return "", Denied()
		}
		item := message.Get(resource).Message()
		if op.CRUDRole == "create" {
			return field(item, "space_id"), nil
		}
		// An update cannot choose its own authorization scope.
		return storedScope(ctx, work, op.Resource, field(item, "id"))
	}
	if id := field(message, "space_id"); id != "" {
		return id, nil
	}
	if kind, ok := idScopeKind(op); ok {
		return storedScope(ctx, work, kind, field(message, "id"))
	}
	return "", Denied()
}

func idScopeKind(op domain.RPCInfo) (string, bool) {
	byID := op.CRUDRole == "get" || op.CRUDRole == "delete" ||
		slices.Contains([]string{"SyncSource", "ComputeSchemaDiff", "GetPageGraph"}, op.Method)
	return op.Resource, byID && op.Resource != ""
}

func storedScope(ctx context.Context, work *Workspace, kind, id string) (string, error) {
	if kind == "space" {
		return id, nil
	}
	return work.Scope(ctx, kind, id)
}

// Check the original session and the current role inside the transaction
// that will use them. Regaining a role never revives a pending request.
func (work *Workspace) requireMemberPermission(ctx context.Context, space, permission string) error {
	if err := work.recheck(ctx, space); err != nil {
		return err
	}
	role, err := work.Role(ctx, space)
	return requireAccess(err == nil && rbac.HasPermission(role, permission))
}

// An absent grant and a failed authorization lookup both fail closed.
func requireAccess(allowed bool) error {
	if !allowed {
		return Denied()
	}
	return nil
}

// Discard the whole value if the final authorization check or commit fails.
func discardOnError[T any](value T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return value, nil
}

// Internal imports and provisioning also use the store without an HTTP
// actor. Every interactive or agent request carries a principal grant.
func (work *Workspace) checkRequestPermission(ctx context.Context, space, permission string) error {
	if _, request := ctx.Value(grantKey{}).(grant); !request && User(ctx).Email == "" {
		return nil
	}
	return work.requireMemberPermission(ctx, space, permission)
}

func (work *Workspace) Authenticate(ctx context.Context, message protoreflect.Message, token, header string) (context.Context, error) {
	op, ok := domain.LookupRPC(ctx, message.Descriptor().FullName())
	if !ok {
		return nil, Denied()
	}
	if op.Public {
		if header != "" {
			return nil, Denied()
		}
		return ctx, nil
	}
	if header != "" {
		return agentRequest(ctx, work, op, header, message)
	}
	actor, err := work.Session(ctx, token)
	if err != nil {
		return nil, err
	}
	ctx = WithUser(ctx, actor)
	return authorize(ctx, work, op, message, digest(token))
}

// A grant belongs to one request. The policy layer rechecks the RPC's own
// role, permission and scope against it before looking up a cached result.
type grantKey struct{}
type grant struct {
	id, role, space, session string
	at                       readCut
	permissions              []string
	home                     *homeRead
	room                     string
	membership               int64
	library                  map[string]bool
	reviews                  map[string]string
	caseTokenDigest          string
	receipt                  *caseReceipt
}

func (work *Workspace) Principal(ctx context.Context) (string, []string, []string, []string, error) {
	access, ok := ctx.Value(grantKey{}).(grant)
	if !ok || access.id == "" {
		return "", nil, nil, nil, LoginRequired()
	}
	return access.id, claim(access.role), access.permissions, claim(access.space), nil
}

func claim(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}

func authorize(ctx context.Context, work *Workspace, op domain.RPCInfo, message protoreflect.Message, session string) (context.Context, error) {
	method := op.Method
	id := User(ctx).principalID()
	switch method {
	case "LogoutAccount", "CurrentAccount", "ChangePassword", "CreateSpace", "ListSpaces", "MySpaces", "AcceptInvitation":
		return work.authorizeAccount(ctx, method, id, session)
	case "DocumentStatus", "SyncDocument", "SaveCompleteDocument":
		return work.authorizeRoom(ctx, session, field(message, "space_id"), field(message, "id"), method)
	}
	space, err := resolve(ctx, work, op, message)
	if err != nil {
		return nil, err
	}
	c, err := work.cut(ctx, space)
	if err != nil {
		return nil, Denied()
	}
	role, err := work.Role(ctx, space)
	if err != nil {
		return nil, err
	}
	if !ValidRole(role) {
		return nil, Denied()
	}
	if method == "InviteMember" && role != "owner" && field(message, "role") != "viewer" {
		return nil, Denied()
	}
	member := grant{id: id, role: role, space: space, session: session, at: c}
	member.trackDelivery(method)
	return context.WithValue(ctx, grantKey{}, member), nil
}

func (g *grant) trackDelivery(method string) {
	switch method {
	case "ListLibrary":
		g.library = map[string]bool{}
	case "ListCaseReviews":
		g.reviews = map[string]string{}
	}
}

func agentRequest(ctx context.Context, work *Workspace, op domain.RPCInfo, header string, request protoreflect.Message) (context.Context, error) {
	method := op.Method
	if method == "WriteCase" {
		return work.authorizeCase(ctx, header, request)
	}
	permission, ok := wikirules.AgentReadPermission(method)
	if !ok {
		return nil, Denied()
	}
	space, err := resolve(ctx, work, op, request)
	if err != nil {
		return nil, err
	}
	return work.agentGrant(ctx, header, space, permission)
}

func (work *Workspace) agentGrant(ctx context.Context, header, space, permission string) (context.Context, error) {
	at, err := work.cut(ctx, space)
	if err != nil {
		return nil, Denied()
	}
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || work.Authorize(ctx, token, space, permission) != nil {
		return nil, Denied()
	}
	// Tokens carry explicit grants only. They never inherit a space membership.
	agent := grant{id: "agent/" + digest(token), space: space, permissions: []string{permission}, at: at}
	return context.WithValue(ctx, grantKey{}, agent), nil
}
