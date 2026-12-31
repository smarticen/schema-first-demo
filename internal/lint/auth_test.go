package lint

import (
	"slices"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestExplicitAuth(t *testing.T) {
	m := typedModel()
	m.receiver.Internal = true
	fds := m.descriptors()
	file := fds.File[0]
	api := file.Service[0]
	add := func(name string, client, server bool) *descriptorpb.MethodOptions {
		method := proto.CloneOf(api.Method[0])
		method.Name, method.Options = proto.String(name), new(descriptorpb.MethodOptions)
		method.ClientStreaming, method.ServerStreaming = proto.Bool(client), proto.Bool(server)
		api.Method = append(api.Method, method)
		return method.Options
	}
	audit := &v2.PortOptions{Policy: &v2.PolicySpec{AuditLog: true}}
	proto.SetExtension(add("Watch", false, true), v2.E_Port, audit)
	proto.SetExtension(add("Upload", true, false), v2.E_Port, audit)
	add("Chat", true, true)
	proto.SetExtension(add("Authenticated", false, false), v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{}}})
	proto.SetExtension(add("Public", true, true), v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{Public: true}}})
	proto.SetExtension(add("Read", false, true), v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: &v2.AuthPolicySpec{}}})
	write := add("Write", false, false)
	auth := &v2.AuthPolicySpec{Permissions: []string{"item:write"}}
	proto.SetExtension(write, v2.E_Port, &v2.PortOptions{Policy: &v2.PolicySpec{Auth: auth, AuditLog: true}})

	if got, err := CheckTopology(fds, nil); err != nil || len(got) != 0 {
		t.Fatalf("opt-in rule changed default topology checks: %v, %v", got, err)
	}
	want := []string{"demo.Sender.Chat", "demo.Sender.Run", "demo.Sender.Upload", "demo.Sender.Watch"}
	for _, target := range []v2.TargetLanguage{v2.TargetLanguage_TARGET_LANGUAGE_GO, v2.TargetLanguage_TARGET_LANGUAGE_TYPESCRIPT} {
		got, err := CheckExplicitAuth(fds, target)
		if err != nil {
			t.Fatal(err)
		}
		var missing []string
		for _, issue := range got {
			if issue.Code != "MISSING_EXPLICIT_AUTH" {
				t.Fatal(issue)
			}
			missing = append(missing, issue.Service)
		}
		if !slices.Equal(missing, want) {
			t.Fatalf("%s: got %v, want %v", target, missing, want)
		}
	}
	auth.Public = true
	if _, err := CheckExplicitAuth(fds, 0); err == nil || !strings.Contains(err.Error(), "public RPC") {
		t.Fatalf("expected contradictory policy error, got %v", err)
	}
}

func TestExplicitAuthApplicationSources(t *testing.T) {
	file := func(pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name: proto.String(pkg + ".proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}},
			Service: []*descriptorpb.ServiceDescriptorProto{{
				Name: proto.String("Service"), Method: []*descriptorpb.MethodDescriptorProto{{
					Name: proto.String("Run"), InputType: proto.String("." + pkg + ".Msg"), OutputType: proto.String("." + pkg + ".Msg"),
				}},
			}},
		}
	}
	app := file("app")
	app.Dependency = []string{"local.proto", "vendor.proto"}
	app.Service[0].Method[0].InputType = proto.String(".vendor.Msg")
	app.Service[0].Method[0].OutputType = proto.String(".local.Msg")
	fds := &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{file("vendor"), file("google.tools"), app, file("local"), file("buf.catalog")}}
	for _, tc := range []struct {
		inputs []string
		want   []string
	}{
		{[]string{"app.proto", "local.proto"}, []string{"app.Service.Run", "local.Service.Run"}},
		// FileToGenerate, not a package prefix, determines RPC ownership.
		{[]string{"app.proto", "local.proto", "google.tools.proto", "buf.catalog.proto"},
			[]string{"app.Service.Run", "buf.catalog.Service.Run", "google.tools.Service.Run", "local.Service.Run"}},
	} {
		got, err := CheckExplicitAuthInFiles(fds, 0, func(path string) bool { return slices.Contains(tc.inputs, path) })
		if err != nil {
			t.Fatal(err)
		}
		var missing []string
		for _, issue := range got {
			missing = append(missing, issue.Service)
		}
		if !slices.Equal(missing, tc.want) {
			t.Fatalf("sources %v: got %v, want %v", tc.inputs, missing, tc.want)
		}
	}
}
