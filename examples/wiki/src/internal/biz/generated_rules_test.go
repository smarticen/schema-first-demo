package biz

import (
	"testing"

	"example.com/wiki/gen/wikirules"
)

func TestGeneratedWikiRulesAuthAndVocabularies(t *testing.T) {
	for _, pub := range []string{"ListDevLetters", "RegisterAccount", "LoginAccount", "ForgotPassword", "ResetPassword"} {
		if method, public := wikirules.RequestMethod("space.v1." + pub + "Request"); !public || method != pub {
			t.Errorf("expected %s to be public", pub)
		}
	}
	for _, priv := range []string{"space.v1.CreateSpaceRequest", "space.v1.ManageMemberRequest", "wiki.v1.WriteCaseRequest", "wiki.v1.SyncDocumentRequest"} {
		if method, public := wikirules.RequestMethod(priv); method == "" || public {
			t.Errorf("expected a private RPC for %s", priv)
		}
	}

	if method, public := wikirules.RequestMethod("unexpected.v1.LoginAccountRequest"); method != "" || public {
		t.Fatal("a matching short name must not grant access")
	}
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
		got, ok := idScopeKind(method)
		if !ok || got != want {
			t.Errorf("idScopeKind(%q) = (%q, %v), want (%q, true)", method, got, ok, want)
		}
	}

	for _, method := range []string{"SyncDocument", "WriteCase", "UnknownRPC"} {
		if kind, ok := idScopeKind(method); ok {
			t.Errorf("%s must not resolve by ID as %s", method, kind)
		}
	}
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
