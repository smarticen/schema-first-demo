package biz

import (
	"testing"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/wikirules"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestGeneratedWikiRulesAuthAndVocabularies(t *testing.T) {
	checkWikiRPCVisibility(t)
	checkAgentReadPermissions(t)
	checkIDScopes(t)
	checkWikiVocabularies(t)
}

func checkWikiRPCVisibility(t *testing.T) {
	for _, pub := range []string{"ListDevLetters", "RegisterAccount", "LoginAccount", "ForgotPassword", "ResetPassword"} {
		if op, ok := domain.LookupRPC(t.Context(), protoreflect.FullName("space.v1."+pub+"Request")); !ok || !op.Public || op.Method != pub {
			t.Errorf("expected %s to be public", pub)
		}
	}
	for _, priv := range []string{"space.v1.CreateSpaceRequest", "space.v1.ManageMemberRequest", "wiki.v1.WriteCaseRequest", "wiki.v1.SyncDocumentRequest"} {
		if op, ok := domain.LookupRPC(t.Context(), protoreflect.FullName(priv)); !ok || op.Public {
			t.Errorf("expected a private RPC for %s", priv)
		}
	}

	if _, ok := domain.LookupRPC(t.Context(), "unexpected.v1.LoginAccountRequest"); ok {
		t.Fatal("a matching short name must not grant access")
	}
}

func checkAgentReadPermissions(t *testing.T) {
	wantAgent := map[string]string{
		"GetWikiPage":       "wiki:read",
		"ListWikiPages":     "wiki:read",
		"ReadPublishedPage": "wiki:read",
		"BrowseDirectory":   "wiki:read",
		"ReadRawSource":     "retrieval:read",
		"GetRawFile":        "retrieval:read",
		"GetRawAsset":       "retrieval:read",
		"SearchKnowledge":   "retrieval:read",
	}
	for method, want := range wantAgent {
		got, ok := wikirules.AgentReadPermission(method)
		if !ok || got != want {
			t.Errorf("AgentReadPermission(%q) = (%q, %v), want (%q, true)", method, got, ok, want)
		}
	}
	for _, denied := range []string{"ListLibrary", "DocumentStatus", "SpaceGraph", "GetPageGraph", "ManageMember", "DeleteSpace"} {
		if perm, ok := wikirules.AgentReadPermission(denied); ok {
			t.Errorf("AgentReadPermission(%q) unexpectedly allowed %q", denied, perm)
		}
	}
}

func checkIDScopes(t *testing.T) {
	wantScope := map[string]string{
		"GetSpace":          "space",
		"DeleteSpace":       "space",
		"GetSource":         "source",
		"DeleteSource":      "source",
		"SyncSource":        "source",
		"GetMetaSchema":     "meta_schema",
		"DeleteMetaSchema":  "meta_schema",
		"ComputeSchemaDiff": "meta_schema",
		"GetWikiPage":       "wiki_page",
		"DeleteWikiPage":    "wiki_page",
		"GetPageGraph":      "wiki_page",
	}
	for method, want := range wantScope {
		pkg := map[string]string{"space": "space", "source": "source", "meta_schema": "metaschema", "wiki_page": "wiki"}[want]
		op, known := domain.LookupRPC(t.Context(), protoreflect.FullName(pkg+".v1."+method+"Request"))
		if !known {
			t.Fatalf("missing operation %s", method)
		}
		got, ok := idScopeKind(op)
		if !ok || got != want {
			t.Errorf("idScopeKind(%q) = (%q, %v), want (%q, true)", method, got, ok, want)
		}
	}

	for _, method := range []string{"SyncDocument", "WriteCase", "UnknownRPC"} {
		op, _ := domain.LookupRPC(t.Context(), protoreflect.FullName("wiki.v1."+method+"Request"))
		if kind, ok := idScopeKind(op); ok {
			t.Errorf("%s must not resolve by ID as %s", method, kind)
		}
	}
}

func checkWikiVocabularies(t *testing.T) {
	for _, scope := range []string{"wiki:read", "retrieval:read", "case:create", "case:review", "unknown"} {
		if (wikirules.ScopeKind(scope) == "read") != (scope == "wiki:read" || scope == "retrieval:read") {
			t.Errorf("unexpected read access for %q", scope)
		}
	}
	if !ValidRole("owner") || !ValidRole("viewer") || ValidRole("account") || ValidRole("") {
		t.Fatalf("unexpected ValidRole results")
	}
	if !validCaseScopes([]string{"case:create", "case:review"}) {
		t.Fatalf("expected case:create + case:review to be valid")
	}
	if validCaseScopes([]string{"case:review"}) {
		t.Fatalf("case:review alone must not authorize any case write")
	}
	if validCaseScopes([]string{"case:create", "wiki:read"}) {
		t.Fatalf("mixing case write and read scope must be rejected")
	}
	if !wikirules.IsOriginalSource("library") || wikirules.IsOriginalSource("markdown") {
		t.Fatalf("unexpected IsOriginalSource classification")
	}
	if !wikirules.IsExternalSource("feishu") || wikirules.IsExternalSource("markdown") {
		t.Fatalf("unexpected IsExternalSource classification")
	}
}
