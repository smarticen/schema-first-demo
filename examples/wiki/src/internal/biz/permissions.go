package biz

import (
	"context"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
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
	for _, kind := range []string{"space", "wiki_page", "source", "meta_schema"} {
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
func resolveID(ctx context.Context, work *Workspace, method, id string) (string, error) {
	switch method {
	case "DeleteSpace", "GetSpace":
		return id, nil
	case "DeleteSource", "GetSource", "SyncSource":
		return work.Scope(ctx, "source", id)
	case "DeleteMetaSchema", "GetMetaSchema", "ComputeSchemaDiff":
		return work.Scope(ctx, "meta_schema", id)
	case "GetPageGraph", "GetWikiPage", "DeleteWikiPage":
		return work.Scope(ctx, "wiki_page", id)
	}
	return "", Denied()
}
func (work *Workspace) Authenticate(ctx context.Context, message protoreflect.Message, token, header string) (context.Context, error) {
	method := strings.TrimSuffix(string(message.Descriptor().Name()), "Request")
	switch method {
	case "ListDevLetters", "RegisterAccount", "LoginAccount", "ForgotPassword", "ResetPassword":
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
	return authorize(ctx, work, method, message)
}

// A grant belongs to one request. The policy layer rechecks the RPC's own
// role, permission and scope against it before looking up a cached result.
type grantKey struct{}
type grant struct {
	id, role, space string
	permissions     []string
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

func authorize(ctx context.Context, work *Workspace, method string, message protoreflect.Message) (context.Context, error) {
	id := "account/" + digest(User(ctx).Email)
	switch method {
	case "LiveDocument", "LogoutAccount", "CurrentAccount", "ChangePassword", "CreateSpace", "ListSpaces", "AcceptInvitation":
		account := grant{id: id, permissions: accountPermissions()}
		return context.WithValue(ctx, grantKey{}, account), nil
	}
	space, err := resolve(ctx, work, method, message)
	if err != nil {
		return nil, err
	}
	role, err := work.Role(ctx, space)
	if err != nil {
		return nil, err
	}
	// Each operation's required roles and permissions already live in Proto.
	permissions := memberPermissions(role)
	if len(permissions) == 0 {
		return nil, Denied()
	}
	if method == "InviteMember" && role != "owner" && field(message, "role") == "admin" {
		return nil, Denied()
	}
	member := grant{id: id, role: role, space: space, permissions: permissions}
	return context.WithValue(ctx, grantKey{}, member), nil
}

func agentRequest(ctx context.Context, work *Workspace, method, header string, request protoreflect.Message) (context.Context, error) {
	permission := "retrieval:read"
	switch method {
	case "GetWikiPage", "ListWikiPages":
		permission = "wiki:read"
	case "ReadRawSource", "GetRawFile", "GetRawAsset", "SearchKnowledge":
	default:
		return nil, Denied()
	}
	space, err := resolve(ctx, work, method, request)
	if err != nil {
		return nil, err
	}
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || work.Authorize(ctx, token, space, permission) != nil {
		return nil, Denied()
	}
	agent := grant{id: "agent/" + digest(token), role: "agent", space: space, permissions: []string{permission}}
	return context.WithValue(ctx, grantKey{}, agent), nil
}
