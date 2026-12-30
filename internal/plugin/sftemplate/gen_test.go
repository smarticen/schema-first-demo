package sftemplate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateTemplatePlugin(t *testing.T) {
	tmplDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmplDir, "INDEX.md.tmpl"), []byte("Module={{.GoModule}} Count={{len .Services}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, "__service___routes.md.tmpl"), []byte("# {{.Service.GoName}}\n{{range .Service.Methods}}- {{.GoName}}\n{{end}}"), 0o644); err != nil {
		t.Fatal(err)
	}

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/order/v1/order.proto"),
		Package: proto.String("order.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/shop/api/order/v1;v1"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Req")},
			{Name: proto.String("Resp")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: proto.String("OrderService"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Submit"), InputType: proto.String(".order.v1.Req"), OutputType: proto.String(".order.v1.Resp")},
				},
			},
		},
	}

	param := "dir=" + tmplDir + ",go_module=example.com/shop,db=sqlite"
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
		Parameter:      proto.String(param),
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen); err != nil {
		t.Fatal(err)
	}
	resp := gen.Response()
	if resp.Error != nil {
		t.Fatalf("plugin error: %s", *resp.Error)
	}
	if len(resp.File) != 2 {
		t.Fatalf("expected 2 generated files, got %d", len(resp.File))
	}
	byName := map[string]string{}
	for _, f := range resp.File {
		byName[f.GetName()] = f.GetContent()
	}
	if !strings.Contains(byName["INDEX.md"], "Module=example.com/shop Count=1") {
		t.Errorf("unexpected INDEX.md: %s", byName["INDEX.md"])
	}
	if !strings.Contains(byName["order_routes.md"], "# OrderService\n- Submit") {
		t.Errorf("unexpected order_routes.md: %s", byName["order_routes.md"])
	}
}

func TestGenerateTemplatePluginWithDataAndSchema(t *testing.T) {
	dir := t.TempDir()
	tmplDir := filepath.Join(dir, "tmpl")
	if err := os.MkdirAll(tmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, "head.partial"), []byte(`{{define "h"}}// @generated for {{.Data.service}}{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, "catalog.ts.tmpl"), []byte("{{template \"h\" .}}\nexport const states = {{toJSON .Data.states}} as const;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(dir, "data.yaml")
	schemaPath := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(dataPath, []byte("service: billing\nstates: [open, paid]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(schemaPath, []byte(`{"type":"object","required":["service","states"],"properties":{"service":{"type":"string"},"states":{"type":"array","items":{"type":"string"}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("api/billing/v1/billing.proto"),
		Package: proto.String("billing.v1"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/shop/api/billing/v1;v1")},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("PayRequest")},
			{Name: proto.String("PayResponse")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{
				Name: proto.String("BillingService"),
				Method: []*descriptorpb.MethodDescriptorProto{
					{Name: proto.String("Pay"), InputType: proto.String(".billing.v1.PayRequest"), OutputType: proto.String(".billing.v1.PayResponse")},
				},
			},
		},
	}

	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
		Parameter:      proto.String("dir=" + tmplDir + ",data=" + dataPath + ",data_schema=" + schemaPath + ",go_module=example.com/shop,db=none"),
	}
	gen, err := (protogen.Options{}).New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(gen); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	resp := gen.Response()
	if len(resp.File) != 1 || resp.File[0].GetName() != "catalog.ts" {
		t.Fatalf("unexpected generated files: %v", resp.File)
	}
	got := resp.File[0].GetContent()
	if !strings.Contains(got, "// @generated for billing") || !strings.Contains(got, `["open","paid"]`) {
		t.Errorf("unexpected catalog.ts:\n%s", got)
	}

	// Negative case: invalid data fails schema validation.
	badData := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badData, []byte("service: 42\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badReq := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
		Parameter:      proto.String("dir=" + tmplDir + ",data=" + badData + ",data_schema=" + schemaPath + ",go_module=example.com/shop,db=none"),
	}
	badGen, err := (protogen.Options{}).New(badReq)
	if err != nil {
		t.Fatal(err)
	}
	if err := Generate(badGen); err == nil || !strings.Contains(err.Error(), "validate template data") {
		t.Fatalf("expected schema validation failure, got %v", err)
	}
}
