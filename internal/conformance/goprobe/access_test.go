package goprobe

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"
	"text/template"

	v2 "schema-first-demo/gen/go/sf/arch/v2"
	"schema-first-demo/internal/semantics"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestAccessMatrix(t *testing.T) {
	const service = "store.v1.InventoryService"
	method := func(name string, auth *v2.AuthPolicySpec) *descriptorpb.MethodDescriptorProto {
		opts := new(descriptorpb.MethodOptions)
		proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: auth}})
		return &descriptorpb.MethodDescriptorProto{Name: proto.String(name), InputType: proto.String(".store.v1.Request"), Options: opts}
	}
	permissions, roles := []string{"write", "read", "write"}, []string{"owner", "sf_probe_other"}
	const other = "sf_probe_other_"
	svc := &descriptorpb.ServiceDescriptorProto{Method: []*descriptorpb.MethodDescriptorProto{
		method("Public", &v2.AuthPolicySpec{Public: true, Permissions: permissions, Roles: roles}),
		method("Private", &v2.AuthPolicySpec{}),
		method("Scoped", &v2.AuthPolicySpec{ScopeField: "tenant", Permissions: permissions, Roles: roles}),
	}}
	cases := challenges(&semantics.Source{Cells: []*semantics.Service{
		{Name: service, Descriptor: svc, LocalFile: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_GO},
		{Name: "internal", Descriptor: svc, LocalFile: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_GO, Internal: true},
		{Name: "import", Descriptor: svc, Language: v2.TargetLanguage_TARGET_LANGUAGE_GO},
		{Name: "other", Descriptor: svc, LocalFile: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT},
	}})
	// Fixed observations keep order, duplicate permissions and role alternatives visible.
	trial := func(m string, auth bool, p, r []string, validations, http, code int, reason string) accessResult {
		return accessResult{Invalid: true, HTTP: http, AccessTrial: semantics.AccessTrial{
			Service: service, Method: m, Authenticated: auth, Permissions: p, Roles: r, Validations: validations, Code: code, Reason: reason,
		}}
	}
	normal := func(m string, auth bool) accessResult {
		r := trial(m, auth, nil, nil, 1, 0, 0, "")
		r.Invalid, r.Calls = false, 1
		return r
	}
	scope := func(role string) accessResult {
		r := trial("Scoped", true, permissions, []string{role}, 1, 403, 7, "SCOPE_DENIED")
		r.Invalid = false
		return r
	}
	seen := []accessResult{
		trial("Public", false, nil, nil, 1, 400, 3, "VALIDATOR"), normal("Public", false),
		trial("Private", false, nil, nil, 0, 401, 16, "UNAUTHENTICATED"),
		trial("Private", true, nil, nil, 1, 400, 3, "VALIDATOR"), normal("Private", true),
		trial("Scoped", false, nil, nil, 0, 401, 16, "UNAUTHENTICATED"),
		trial("Scoped", true, []string{"read"}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, []string{other, "read", other}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, []string{"write", "write"}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, []string{"write", other, "write"}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, []string{"read"}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, []string{other, "read", other}, roles, 0, 403, 7, "PERMISSION_DENIED"),
		trial("Scoped", true, permissions, nil, 0, 403, 7, "ROLE_DENIED"),
		trial("Scoped", true, permissions, []string{other}, 0, 403, 7, "ROLE_DENIED"),
		trial("Scoped", true, permissions, []string{"owner"}, 1, 400, 3, "VALIDATOR"), scope("owner"),
		trial("Scoped", true, permissions, []string{"sf_probe_other"}, 1, 400, 3, "VALIDATOR"), scope("sf_probe_other"),
	}
	got, err := checkAccess(cases, seen, false)
	if err != nil {
		t.Fatal(err)
	}
	var want []semantics.AccessTrial
	for _, r := range seen {
		if r.Invalid {
			want = append(want, r.AccessTrial)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("matrix %+v, want %+v", got, want)
	}
	for _, idx := range []int{1, 7, 13, 15, 17} {
		changed := append([]accessResult(nil), seen...)
		changed[idx].Calls++
		if partial, err := checkAccess(cases, changed, false); err == nil || partial != nil {
			t.Fatalf("ignored terminal call count %d: %v", idx, partial)
		}
	}
	for _, bridge := range []bool{false, true} {
		var buf bytes.Buffer
		b := build{Module: "example.com/store", Access: cases, Connect: bridge}
		if err := template.Must(template.New("observer").Parse(observer)).Execute(&buf, b); err != nil {
			t.Fatal(err)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), "observer.go", buf.Bytes(), parser.SkipObjectResolution); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "server.SFObserveConnectError(") != bridge {
			t.Fatalf("connect bridge=%v", bridge)
		}
	}
}

func TestRoleChallengesUseEffectiveGrants(t *testing.T) {
	// Same shape as Wiki ListMembers: viewer itself supplies the permission.
	opts := new(descriptorpb.MethodOptions)
	proto.SetExtension(opts, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{
		Permissions: []string{"space:read"}, Roles: []string{"viewer"},
	}}})
	method := &descriptorpb.MethodDescriptorProto{Name: proto.String("ListMembers"), Options: opts}
	src := &semantics.Source{
		Cells: []*semantics.Service{{LocalFile: true, Language: v2.TargetLanguage_TARGET_LANGUAGE_GO,
			Descriptor: &descriptorpb.ServiceDescriptorProto{Method: []*descriptorpb.MethodDescriptorProto{method}}}},
		Grants: []semantics.Grant{
			{Name: "viewer", Roles: []string{"viewer"}, Permissions: []string{"space:read"}},
			{Name: "editor", Roles: []string{"editor", "viewer"}, Permissions: []string{"space:read"}},
			{Name: "account", Roles: []string{"account"}, Permissions: []string{"space:read"}},
			{Name: "sf_probe_other", Roles: []string{"sf_probe_other"}},
		},
	}
	var got []string
	for _, c := range challenges(src) {
		if c.Invalid && c.Authenticated {
			got = append(got, strings.Join(c.Roles, ",")+"/"+strings.Join(c.Permissions, ",")+"/"+c.want.Reason)
		}
	}
	want := []string{
		"//PERMISSION_DENIED", "/sf_probe_other_/PERMISSION_DENIED",
		"/space:read/ROLE_DENIED", "sf_probe_other_/space:read/ROLE_DENIED", "viewer/space:read/VALIDATOR",
		"viewer//VALIDATOR", "editor//VALIDATOR", "account//ROLE_DENIED", "sf_probe_other//PERMISSION_DENIED",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAccessEvidenceRejectsDrift(t *testing.T) {
	cases := []challenge{{Operation: "/store.v1.InventoryService/Write", Case: "missing read", Authenticated: true, Invalid: true, Permissions: []string{"write"}, Roles: []string{"editor"},
		want: accessOutcome{HTTP: 403, Code: 7, Reason: "PERMISSION_DENIED"}}}
	for _, tc := range []struct {
		name   string
		change func(*accessResult)
	}{
		{"observed", nil},
		{"other method", func(r *accessResult) { r.Method = "Read" }},
		{"normal instead of invalid", func(r *accessResult) { r.Invalid = false }},
		{"auth bypass", func(r *accessResult) { r.Authenticated = false }},
		{"permission changed", func(r *accessResult) { r.Permissions = nil }},
		{"role changed", func(r *accessResult) { r.Roles = nil }},
		{"validator before auth", func(r *accessResult) { r.Validations++ }},
		{"business before auth", func(r *accessResult) { r.Calls++ }},
		{"HTTP", func(r *accessResult) { r.HTTP = 401 }},
		{"gRPC", func(r *accessResult) { r.Code = 16 }},
		{"reason", func(r *accessResult) { r.Reason = "ROLE_DENIED" }},
		{"no bridge", func(r *accessResult) { r.Connect = nil }},
		{"bridge code", func(r *accessResult) { r.Connect.Code = 3 }},
		{"bridge reason", func(r *accessResult) { r.Connect.Reason = "ROLE_DENIED" }},
		{"bridge extra headers", func(r *accessResult) { r.Connect.Headers++ }},
		{"bridge details", func(r *accessResult) { r.Connect.Details++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const raw = `{"Service":"store.v1.InventoryService","Method":"Write","Invalid":true,"Authenticated":true,"Permissions":["write"],"Roles":["editor"],"Calls":0,"Validations":0,"HTTP":403,"Code":7,"Reason":"PERMISSION_DENIED","Connect":{"Code":7,"Reason":"PERMISSION_DENIED","Headers":1,"Details":0}}`
			var r accessResult
			if err := json.Unmarshal([]byte(raw), &r); err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				tc.change(&r)
			}
			got, err := checkAccess(cases, []accessResult{r}, true)
			if tc.change == nil {
				if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], r.AccessTrial) {
					t.Fatalf("observed %+v: %v", got, err)
				}
			} else if err == nil || got != nil || !strings.Contains(err.Error(), "policy execution") {
				t.Fatalf("accepted altered result %+v: %v", got, err)
			}
		})
	}
}
