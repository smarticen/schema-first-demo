package biz

import (
	"context"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	"example.com/wiki/api/space/v1/rbac"
	"example.com/wiki/gen/wikirules"
)

func field(message protoreflect.Message, name string) string {
	descriptor := message.Descriptor().Fields().ByName(protoreflect.Name(name))
	if descriptor == nil {
		return ""
	}
	return message.Get(descriptor).String()
}
func resolve(ctx context.Context, work *Workspace, method string, message protoreflect.Message) (string, error) {
	if method == "RetryFailedItems" {
		return work.Scope(ctx, "run", field(message, "run_id"))
	}
	if id := field(message, "space_id"); id != "" {
		return id, nil
	}
	for _, kind := range wikirules.ResourceFields {
		if descriptor := message.Descriptor().Fields().ByName(protoreflect.Name(kind)); descriptor != nil {
			item := message.Get(descriptor).Message()
			if strings.HasPrefix(method, "Create") {
				return field(item, "space_id"), nil
			}
			if kind == "space" {
				return field(item, "id"), nil
			}
			return work.Scope(ctx, kind, field(item, "id"))
		}
	}
	return resolveID(ctx, work, method, field(message, "id"))
}

// Only these operations accept an ID in place of an explicit space.
func idScopeKind(method string) (string, bool) {
	switch method {
	case "DeleteSpace", "GetSpace":
		return "space", true
	case "DeleteSource", "GetSource", "SyncSource":
		return "source", true
	case "DeleteMetaSchema", "GetMetaSchema", "ComputeSchemaDiff":
		return "meta_schema", true
	case "GetPageGraph", "GetWikiPage", "DeleteWikiPage":
		return "wiki_page", true
	}
	return "", false
}

func resolveID(ctx context.Context, work *Workspace, method, id string) (string, error) {
	kind, ok := idScopeKind(method)
	if !ok {
		return "", Denied()
	}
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
	if err != nil || !rbac.HasPermission(role, permission) {
		return Denied()
	}
	return nil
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
	method, public := wikirules.RequestMethod(string(message.Descriptor().FullName()))
	if method == "" {
		return nil, Denied()
	}
	if public {
		if header != "" {
			return nil, Denied()
		}
		return ctx, nil
	}
	if header != "" {
		return agentRequest(ctx, work, method, header, message)
	}
	actor, err := work.Session(ctx, token)
	if err != nil {
		return nil, err
	}
	ctx = WithUser(ctx, actor)
	return authorize(ctx, work, method, message, digest(token))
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
}

func (work *Workspace) Principal(ctx context.Context) (string, []string, []string, []string, error) {
	access, ok := ctx.Value(grantKey{}).(grant)
	if !ok || access.id == "" {
		return "", nil, nil, nil, LoginRequired()
	}
	var roles, scopes []string
	if access.role != "" {
		roles = []string{access.role}
	}
	if access.space != "" {
		scopes = []string{access.space}
	}
	return access.id, roles, access.permissions, scopes, nil
}

func authorize(ctx context.Context, work *Workspace, method string, message protoreflect.Message, session string) (context.Context, error) {
	id := User(ctx).principalID()
	switch method {
	case "LogoutAccount", "CurrentAccount", "ChangePassword", "CreateSpace", "ListSpaces", "MySpaces", "AcceptInvitation":
		return work.authorizeAccount(ctx, method, id, session)
	case "DocumentStatus", "SyncDocument", "SaveCompleteDocument":
		return work.authorizeRoom(ctx, session, field(message, "space_id"), field(message, "id"), method)
	}
	space, err := resolve(ctx, work, method, message)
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

func agentRequest(ctx context.Context, work *Workspace, method, header string, request protoreflect.Message) (context.Context, error) {
	if method == "WriteCase" {
		return work.authorizeCase(ctx, header, request)
	}
	permission, ok := wikirules.AgentReadPermission(method)
	if !ok {
		return nil, Denied()
	}
	space, err := resolve(ctx, work, method, request)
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
