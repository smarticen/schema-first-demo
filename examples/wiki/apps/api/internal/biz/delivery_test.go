package biz

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/wiki/internal/domain"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Each predicate fails differently so a missing or misrouted guard cannot pass.
type deliveryProbe struct{ domain.Application }

func (deliveryProbe) CheckHomeDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("home")
}

func (deliveryProbe) CheckAccountDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("account")
}

func (deliveryProbe) CheckContentDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("content")
}

func (deliveryProbe) CheckPermissionDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("permission")
}

func (deliveryProbe) CheckRoomDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("room")
}

func (deliveryProbe) CheckTokenDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("token")
}

func (deliveryProbe) CheckCaseDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("case")
}

func (deliveryProbe) CheckInboxDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("inbox")
}

func (deliveryProbe) CheckLibraryDelivery(context.Context, protoreflect.Message, protoreflect.Message) error {
	return errors.New("library")
}

// Frozen from the previous delivery policy, independent of method annotations.
func TestDeliveryPolicy(t *testing.T) {
	for _, tc := range []struct{ service, guard, methods string }{
		{"space.v1.SpaceService", "home", "ListSpaces MySpaces AcceptInvitation"},
		{"space.v1.SpaceService", "account", "CurrentAccount"},
		{"space.v1.SpaceService", "permission", "GetSpace ListMembers ListAgentTokens"},
		{"space.v1.SpaceService", "token", "IssueAgentToken"},
		{"wiki.v1.WikiService", "content", "BrowseDirectory ReadPublishedPage GetWikiPage ListWikiPages GetPageGraph SpaceGraph"},
		{"wiki.v1.WikiService", "inbox", "ListCaseReviews"},
		{"wiki.v1.WikiService", "case", "WriteCase"},
		{"wiki.v1.WikiService", "room", "DocumentStatus SyncDocument SaveCompleteDocument"},
		{"wiki.v1.WikiService", "library", "ListLibrary"},
		{"wiki.v1.WikiService", "permission", "ReviewCase ListReadingLists DeleteReadingList"},
		{"wiki.v1.WikiService", "content", "GetReadingList CreateReadingList UpdateReadingList ChangeReadingListPage"},
		{"retrieval.v1.RetrievalService", "content", "SearchKnowledge ReadRawSource GetRawFile GetRawAsset"},
		{"source.v1.SourceService", "content", "PreviewWithdrawal GetSource ListSources DescribeConnector"},
		{"refresh.v1.RefreshService", "content", "ListRefreshRuns"},
		{"metaschema.v1.MetaSchemaService", "content", "InspectGovernance PreviewEvolution ComputeSchemaDiff"},
		{"metaschema.v1.MetaSchemaService", "permission", "GetMetaSchema ListMetaSchemas"},
	} {
		for _, method := range strings.Fields(tc.methods) {
			path := "/" + tc.service + "/" + method
			err := domain.CheckOperationDelivery(t.Context(), deliveryProbe{}, path, nil, nil)
			if err == nil || err.Error() != tc.guard {
				t.Errorf("%s: expected %s rejection, got %v", path, tc.guard, err)
			}
			// No grant, or a grant for the opposite scope, leaves this check inactive.
			other := grant{}
			if tc.guard == "home" || tc.guard == "account" {
				other.space = "another"
			}
			for _, ctx := range []context.Context{t.Context(), context.WithValue(t.Context(), grantKey{}, other)} {
				if err := domain.CheckOperationDelivery(ctx, new(Workspace), path, nil, nil); err != nil {
					t.Errorf("%s: unexpected check: %v", path, err)
				}
			}
		}
	}
	for _, path := range []string{"/source.v1.SourceService/CreateSource", "/space.v1.SpaceService/LogoutAccount", "/other.v1.Service/ListSpaces"} {
		if domain.OperationDeliveryGuard(deliveryProbe{}, path) != nil {
			t.Errorf("unexpected guard on %s", path)
		}
	}
}
