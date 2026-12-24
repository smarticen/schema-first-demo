package biz

import (
	"context"
	"google.golang.org/protobuf/reflect/protoreflect"
	"strings"
)

var minimum = map[string]int{"ListMembers": 1, "GetSpace": 1, "ListWikiPages": 1, "GetWikiPage": 1, "GetPageGraph": 1, "SpaceGraph": 1, "ListMetaSchemas": 1, "GetMetaSchema": 1, "ListLibrary": 1, "SearchKnowledge": 1, "ReadRawSource": 1, "GetRawFile": 1, "GetRawAsset": 1, "ListRefreshRuns": 1, "CreateWikiPage": 2, "UpdateWikiPage": 2, "DeleteWikiPage": 2, "SaveLibraryItem": 2, "SyncDocument": 2, "GetSource": 3, "ListSources": 3, "CreateSource": 3, "UpdateSource": 3, "DeleteSource": 3, "SyncSource": 3, "CreateMetaSchema": 3, "UpdateMetaSchema": 3, "DeleteMetaSchema": 3, "ComputeSchemaDiff": 3, "TriggerRefresh": 3, "RetryFailedItems": 3, "UpdateSpace": 3, "InviteMember": 3, "ManageMember": 3, "IssueAgentToken": 3, "DeleteSpace": 4}
var level = map[string]int{"owner": 4, "admin": 3, "editor": 2, "viewer": 1}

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
	case "RegisterAccount", "LoginAccount", "ForgotPassword", "ResetPassword":
		if header != "" {
			return nil, Denied()
		}
		return ctx, nil
	}
	if header != "" {
		return ctx, agentRequest(ctx, work, method, header, message)
	}
	actor, err := work.Session(ctx, token)
	if err != nil {
		return nil, err
	}
	ctx = WithUser(ctx, actor)
	return ctx, authorize(ctx, work, method, message)
}
func authorize(ctx context.Context, work *Workspace, method string, message protoreflect.Message) error {
	switch method {
	case "LiveDocument", "LogoutAccount", "CurrentAccount", "ChangePassword", "CreateSpace", "ListSpaces", "AcceptInvitation":
		return nil
	}
	required, ok := minimum[method]
	if !ok {
		return Denied()
	}
	space, err := resolve(ctx, work, method, message)
	if err != nil {
		return err
	}
	role, err := work.Role(ctx, space)
	if err != nil {
		return err
	}
	if level[role] < required {
		return Denied()
	}
	if method == "InviteMember" && role != "owner" && field(message, "role") == "admin" {
		return Denied()
	}
	return nil
}
func agentRequest(ctx context.Context, work *Workspace, method, header string, request protoreflect.Message) error {
	scope := "retrieval:read"
	switch method {
	case "GetWikiPage", "ListWikiPages":
		scope = "wiki:read"
	case "ReadRawSource", "GetRawFile", "GetRawAsset", "SearchKnowledge":
	default:
		return Denied()
	}
	space, err := resolve(ctx, work, method, request)
	if err != nil {
		return err
	}
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || work.Authorize(ctx, token, space, scope) != nil {
		return Denied()
	}
	return nil
}
