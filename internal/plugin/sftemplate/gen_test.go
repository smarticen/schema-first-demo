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
