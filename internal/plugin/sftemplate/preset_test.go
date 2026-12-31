package sftemplate

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v2 "schema-first-demo/gen/go/sf/arch/v2"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func syntheticMCPRequest(param string) *pluginpb.CodeGeneratorRequest {
	methodOpts := &descriptorpb.MethodOptions{}
	proto.SetExtension(methodOpts, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{Get: "/v1/items/{id}"},
	})
	proto.SetExtension(methodOpts, v2.E_Port, &v2.PortOptions{
		Meta: map[string]string{"mcp_tool": "catalog_get_item"},
	})

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("catalog/v1/catalog.proto"),
		Package: proto.String("catalog.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/catalog/api/catalog/v1;catalogv1"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("GetItemRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{Name: proto.String("id"), Number: proto.Int32(1), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
				},
			},
			{Name: proto.String("Item")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: proto.String("CatalogService"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{
						Name:       proto.String("GetItem"),
						InputType:  proto.String(".catalog.v1.GetItemRequest"),
						OutputType: proto.String(".catalog.v1.Item"),
						Options:    methodOpts,
					},
				},
			},
		},
	}

	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
		Parameter:      proto.String(param),
	}
}

func TestBuiltInPresets(t *testing.T) {
	t.Run("mcp", func(t *testing.T) {
		gen, err := (protogen.Options{}).New(syntheticMCPRequest("preset=mcp,go_module=example.com/catalog"))
		if err != nil {
			t.Fatal(err)
		}
		if err := Generate(gen); err != nil {
			t.Fatal(err)
		}
		files := gen.Response().File
		if len(files) != 1 || files[0].GetName() != "mcp_tools_gen.go" {
			t.Fatalf("unexpected generated files: %+v", files)
		}
		body := files[0].GetContent()
		if _, err := parser.ParseFile(token.NewFileSet(), "mcp_tools_gen.go", body, parser.AllErrors); err != nil {
			t.Fatalf("generated Go does not parse: %v\n%s", err, body)
		}
		for _, want := range []string{
			"type MCPToolSpec struct",
			"func MCPTools() []MCPToolSpec",
			"func RegisterMCPHTTPEndpoint(srv *http.Server)",
			`"catalog_get_item"`,
			`"catalog.v1.CatalogService"`,
			`"/v1/items/{id}"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("mcp_tools_gen.go missing %q:\n%s", want, body)
			}
		}
	})

	t.Run("agent-skill", func(t *testing.T) {
		gen, err := (protogen.Options{}).New(syntheticMCPRequest("preset=agent-skill,go_module=example.com/catalog"))
		if err != nil {
			t.Fatal(err)
		}
		if err := Generate(gen); err != nil {
			t.Fatal(err)
		}
		files := gen.Response().File
		if len(files) != 1 || files[0].GetName() != "SKILL.md" {
			t.Fatalf("unexpected generated files: %+v", files)
		}
		body := files[0].GetContent()
		for _, want := range []string{
			"name: generated-agent-skill",
			"`catalog_get_item`",
			"`catalog.v1.CatalogService.GetItem`",
			"`GET /v1/items/{id}`",
			"`id`",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("SKILL.md missing %q:\n%s", want, body)
			}
		}
	})

	for _, tc := range []struct {
		name  string
		param string
		want  string
	}{
		{"neither", "go_module=example.com/catalog", "dir=<template_dir> or preset="},
		{"both", "dir=./x,preset=mcp", "either dir or preset, not both"},
		{"unknown", "preset=nope", "unknown template preset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gen, err := (protogen.Options{}).New(syntheticMCPRequest(tc.param))
			if err != nil {
				t.Fatal(err)
			}
			if err := Generate(gen); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestReactActionsPresetWithData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actions.yaml")
	const spec = "buttons: {open: link}\nmenu: flyout\nguarded: {inspect: {as: open, label: Read, method: catalog.v1.CatalogService.GetItem}}\n"
	if err := os.WriteFile(path, []byte(spec), 0600); err != nil {
		t.Fatal(err)
	}
	req := syntheticMCPRequest("preset=react-actions,data=" + path + ",go_module=example.com/catalog,db=none")
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen); err != nil {
		t.Fatal(err)
	}
	out := gen.Response().GetFile()
	if len(out) != 1 || out[0].GetName() != "actions.tsx" || !strings.Contains(out[0].GetContent(), `access.can(services["catalog.v1.CatalogService"].method.getItem)`) {
		t.Fatalf("unexpected generated actions: %v", out)
	}
}
