package goprobe

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestOfficialBindingTokens(t *testing.T) {
	const source = "// version 1\npackage api\ntype Item struct { Title string `protobuf:\"bytes,1,opt,name=title,proto3\"` }\n" +
		"func (v *Item) GetTitle() string { return v.Title }\n" +
		"func (c client) Get() { c.Invoke(ctx, Get_FullMethodName, in, out) }\n"
	for _, tc := range []struct {
		name, old, replacement string
		changed                bool
	}{
		{"header", "// version 1", "// version 2\n// hand-edited documentation", false},
		{"spacing", "return v.Title", "return   v.Title", false},
		{"inline comment", "return v.Title", "return /* comment */ v.Title", false},
		{"struct tag", "bytes,1", "bytes,9", true},
		{"getter", "return v.Title", "return v.Category", true},
		{"client operation", "Get_FullMethodName", "List_FullMethodName", true},
		{"compiler directive", "func (v", "//go:noinline\nfunc (v", true},
		{"build constraint", "// version 1", "//go:build linux\n", true},
		{"legacy build constraint", "// version 1", "// +build unix\n", true},
		{"line directive", "// version 1", "//line elsewhere.go:1", true},
		{"inserted semicolon", "return v.Title", "return /*\n*/ v.Title", true},
		{"unterminated comment", "// version 1", "/*", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Replace(source, tc.old, tc.replacement, 1)
			if diff := bindingDifference([]byte(source), []byte(got)); (diff != 0) != tc.changed {
				t.Fatalf("changed=%t, first differing line %d", tc.changed, diff)
			}
		})
	}
}

func TestOfficialResponseCoverage(t *testing.T) {
	gen := &protogen.Plugin{Files: []*protogen.File{
		{GeneratedFilenamePrefix: "dto/types", Generate: true},
		{GeneratedFilenamePrefix: "store/service", Generate: true, Services: []*protogen.Service{{}}},
		{GeneratedFilenamePrefix: "imported/remote", Services: []*protogen.Service{{}}},
	}}
	message := &pluginpb.CodeGeneratorResponse_File{Name: proto.String("dto/types.pb.go"), Content: proto.String("package dto")}
	service := &pluginpb.CodeGeneratorResponse_File{Name: proto.String("store/service.pb.go"), Content: proto.String("package store")}
	grpc := &pluginpb.CodeGeneratorResponse_File{Name: proto.String("store/service_grpc.pb.go"), Content: proto.String("package store")}
	for _, tc := range []struct {
		name, plugin string
		files        []*pluginpb.CodeGeneratorResponse_File
		valid        bool
	}{
		{"all messages", "protoc-gen-go", []*pluginpb.CodeGeneratorResponse_File{service, message}, true},
		{"all services", "protoc-gen-go-grpc", []*pluginpb.CodeGeneratorResponse_File{grpc}, true},
		{"empty messages", "protoc-gen-go", nil, false},
		{"empty services", "protoc-gen-go-grpc", nil, false},
		{"missing binding", "protoc-gen-go", []*pluginpb.CodeGeneratorResponse_File{service}, false},
		{"empty body", "protoc-gen-go-grpc", []*pluginpb.CodeGeneratorResponse_File{{Name: grpc.Name}}, false},
		{"duplicate", "protoc-gen-go-grpc", []*pluginpb.CodeGeneratorResponse_File{grpc, grpc}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkCoverage(tc.plugin, gen, tc.files); (err == nil) != tc.valid {
				t.Fatalf("valid=%t: %v", tc.valid, err)
			}
		})
	}
}
